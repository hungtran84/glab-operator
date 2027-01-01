package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"
)

var labSessionGVR = schema.GroupVersionResource{
	Group:    "lab.glab.io",
	Version:  "v1alpha1",
	Resource: "labsessions",
}

type EnvironmentTarget struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	PodName   string   `json:"podName,omitempty"`
	Container string   `json:"container,omitempty"`
	Command   []string `json:"command,omitempty"`
	Ready     bool     `json:"ready,omitempty"`
}

type Session struct {
	SessionID    string              `json:"sessionId"`
	ScenarioID   string              `json:"scenarioId"`
	User         string              `json:"user"`
	Status       string              `json:"status"`
	Namespace    string              `json:"namespace,omitempty"`
	ShellPodName string              `json:"shellPodName,omitempty"`
	Message      string              `json:"message,omitempty"`
	TTLSeconds   int32               `json:"ttlSeconds"`
	CreatedAt    time.Time           `json:"createdAt"`
	ExpiresAt    *time.Time          `json:"expiresAt,omitempty"`
	Environments []EnvironmentTarget `json:"environments,omitempty"`
}

type CheckItem struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

type CheckResult struct {
	SessionID  string      `json:"sessionId"`
	ScenarioID string      `json:"scenarioId"`
	Passed     bool        `json:"passed"`
	Message    string      `json:"message"`
	Checks     []CheckItem `json:"checks"`
}

type termSizeQueue struct {
	ch chan remotecommand.TerminalSize
}

func newTermSizeQueue() *termSizeQueue {
	return &termSizeQueue{ch: make(chan remotecommand.TerminalSize, 8)}
}

func (q *termSizeQueue) Next() *remotecommand.TerminalSize {
	sz, ok := <-q.ch
	if !ok {
		return nil
	}
	return &sz
}

func (q *termSizeQueue) Push(cols, rows uint16) {
	if cols == 0 || rows == 0 {
		return
	}
	select {
	case q.ch <- remotecommand.TerminalSize{Width: cols, Height: rows}:
	default:
	}
}

func (q *termSizeQueue) Close() {
	close(q.ch)
}

type termSession struct {
	stdin  *io.PipeWriter
	sizes  *termSizeQueue
	cancel context.CancelFunc
}

type Agent struct {
	logger    *slog.Logger
	restCfg   *rest.Config
	cs        *kubernetes.Clientset
	dyn       dynamic.Interface
	namespace string
	serverID  string
	capacity  int
	hubURL    string
	token     string

	wsMu  sync.Mutex
	ws    *websocket.Conn
	connected bool

	termMu sync.Mutex
	terms  map[string]*termSession
}

func (a *Agent) writeJSON(v any) error {
	a.wsMu.Lock()
	defer a.wsMu.Unlock()
	if a.ws == nil {
		return errors.New("not connected")
	}
	_ = a.ws.SetWriteDeadline(time.Now().Add(15 * time.Second))
	return a.ws.WriteJSON(v)
}

func unstructuredToSession(u *unstructured.Unstructured) *Session {
	spec, _ := u.Object["spec"].(map[string]any)
	status, _ := u.Object["status"].(map[string]any)

	str := func(m map[string]any, k string) string {
		if m == nil {
			return ""
		}
		v, _ := m[k].(string)
		return v
	}

	phase := str(status, "phase")
	if phase == "" {
		phase = "Provisioning"
	}
	ttl := int32(7200)
	if v, ok := spec["ttlSeconds"].(int64); ok && v > 0 {
		ttl = int32(v)
	}
	var expiresAt *time.Time
	if s := str(status, "expiresAt"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			expiresAt = &t
		}
	}
	var envs []EnvironmentTarget
	if rawEnvs, ok := status["environments"].([]any); ok {
		for _, item := range rawEnvs {
			em, ok := item.(map[string]any)
			if !ok {
				continue
			}
			var cmd []string
			if rawCmd, ok := em["command"].([]any); ok {
				for _, c := range rawCmd {
					if cs, ok := c.(string); ok {
						cmd = append(cmd, cs)
					}
				}
			}
			ready, _ := em["ready"].(bool)
			envs = append(envs, EnvironmentTarget{
				Name:      str(em, "name"),
				Type:      str(em, "type"),
				PodName:   str(em, "podName"),
				Container: str(em, "container"),
				Command:   cmd,
				Ready:     ready,
			})
		}
	}

	return &Session{
		SessionID:    u.GetName(),
		ScenarioID:   str(spec, "scenario"),
		User:         str(spec, "user"),
		Status:       phase,
		Namespace:    str(status, "namespace"),
		ShellPodName: str(status, "shellPodName"),
		Message:      str(status, "message"),
		TTLSeconds:   ttl,
		CreatedAt:    u.GetCreationTimestamp().Time,
		ExpiresAt:    expiresAt,
		Environments: envs,
	}
}

func (a *Agent) createLab(ctx context.Context, user, scenarioID, sessionID string) (*Session, error) {
	obj := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "lab.glab.io/v1alpha1",
			"kind":       "LabSession",
			"metadata": map[string]any{
				"name":      sessionID,
				"namespace": a.namespace,
				"labels": map[string]any{
					"lab.glab.io/managed-by": "glab-server-agent",
					"lab.glab.io/server-id":  a.serverID,
				},
			},
			"spec": map[string]any{
				"user":               user,
				"scenario":           scenarioID,
				"ttlSeconds":         int64(7200),
				"idleTimeoutSeconds": int64(1800),
			},
		},
	}
	created, err := a.dyn.Resource(labSessionGVR).Namespace(a.namespace).Create(ctx, obj, metav1.CreateOptions{})
	if err != nil {
		return nil, err
	}
	return unstructuredToSession(created), nil
}

func (a *Agent) getLab(ctx context.Context, sessionID string) (*Session, error) {
	obj, err := a.dyn.Resource(labSessionGVR).Namespace(a.namespace).Get(ctx, sessionID, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, errors.New("lab session not found")
		}
		return nil, err
	}
	return unstructuredToSession(obj), nil
}

func (a *Agent) deleteLab(ctx context.Context, sessionID string) error {
	err := a.dyn.Resource(labSessionGVR).Namespace(a.namespace).Delete(ctx, sessionID, metav1.DeleteOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}

func (a *Agent) countLabs(ctx context.Context) int {
	list, err := a.dyn.Resource(labSessionGVR).Namespace(a.namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return 0
	}
	return len(list.Items)
}

func (a *Agent) openTerminal(ctx context.Context, termID, sessionID, envName string) {
	sess, err := a.getLab(ctx, sessionID)
	if err != nil || sess.Status != "Ready" || sess.Namespace == "" {
		_ = a.writeJSON(map[string]any{
			"type":   "term_close",
			"termId": termID,
			"reason": "lab not ready",
		})
		return
	}

	podName := sess.ShellPodName
	if podName == "" {
		podName = "lab-shell"
	}
	container := "shell"
	command := []string{"/bin/sh"}
	if len(sess.Environments) > 0 {
		target := sess.Environments[0]
		if envName != "" {
			for _, e := range sess.Environments {
				if e.Name == envName {
					target = e
					break
				}
			}
		}
		if target.PodName != "" {
			podName = target.PodName
		}
		if target.Container != "" {
			container = target.Container
		}
		if len(target.Command) > 0 {
			command = target.Command
		}
	}

	tCtx, cancel := context.WithCancel(ctx)
	stdinR, stdinW := io.Pipe()
	sq := newTermSizeQueue()
	sq.Push(100, 30)

	a.termMu.Lock()
	a.terms[termID] = &termSession{stdin: stdinW, sizes: sq, cancel: cancel}
	a.termMu.Unlock()

	defer func() {
		a.termMu.Lock()
		delete(a.terms, termID)
		a.termMu.Unlock()
		_ = stdinW.Close()
		sq.Close()
		cancel()
		_ = a.writeJSON(map[string]any{
			"type":   "term_close",
			"termId": termID,
			"reason": "exec ended",
		})
	}()

	req := a.cs.CoreV1().RESTClient().Post().
		Resource("pods").
		Name(podName).
		Namespace(sess.Namespace).
		SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: container,
			Command:   command,
			Stdin:     true,
			Stdout:    true,
			Stderr:    true,
			TTY:       true,
		}, scheme.ParameterCodec)

	exec, err := remotecommand.NewSPDYExecutor(a.restCfg, http.MethodPost, req.URL())
	if err != nil {
		a.logger.Error("spdy executor failed", "termId", termID, "err", err)
		return
	}

	outWriter := &termWSWriter{agent: a, termID: termID}
	if err := exec.StreamWithContext(tCtx, remotecommand.StreamOptions{
		Stdin:             stdinR,
		Stdout:            outWriter,
		Stderr:            outWriter,
		Tty:               true,
		TerminalSizeQueue: sq,
	}); err != nil {
		a.logger.Info("terminal stream closed", "termId", termID, "err", err)
	}
}

type termWSWriter struct {
	agent  *Agent
	termID string
}

func (w *termWSWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if err := w.agent.writeJSON(map[string]any{
		"type":   "term_output",
		"termId": w.termID,
		"data":   string(p),
	}); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (a *Agent) handleMessage(ctx context.Context, raw []byte) {
	var msg map[string]any
	if err := json.Unmarshal(raw, &msg); err != nil {
		return
	}
	typ, _ := msg["type"].(string)
	reqID, _ := msg["reqId"].(string)
	str := func(k string) string {
		v, _ := msg[k].(string)
		return v
	}

	reply := func(ok bool, data any, errMsg string) {
		if reqID == "" {
			return
		}
		resp := map[string]any{
			"type":  "response",
			"reqId": reqID,
			"ok":    ok,
		}
		if ok {
			resp["data"] = data
		} else {
			resp["error"] = errMsg
		}
		if err := a.writeJSON(resp); err != nil {
			a.logger.Warn("failed to send response", "reqId", reqID, "err", err)
		}
	}

	switch typ {
	case "create_lab":
		sess, err := a.createLab(ctx, str("user"), str("scenarioId"), str("sessionId"))
		if err != nil {
			reply(false, nil, err.Error())
			return
		}
		a.logger.Info("created lab session", "sessionId", sess.SessionID, "scenario", sess.ScenarioID)
		reply(true, sess, "")
	case "get_lab":
		sess, err := a.getLab(ctx, str("sessionId"))
		if err != nil {
			reply(false, nil, err.Error())
			return
		}
		reply(true, sess, "")
	case "delete_lab":
		if err := a.deleteLab(ctx, str("sessionId")); err != nil {
			reply(false, nil, err.Error())
			return
		}
		a.logger.Info("deleted lab session", "sessionId", str("sessionId"))
		reply(true, map[string]any{"deleted": true}, "")
	case "check_lab":
		sess, err := a.getLab(ctx, str("sessionId"))
		if err != nil {
			reply(false, nil, err.Error())
			return
		}
		passed := sess.Status == "Ready"
		reply(true, CheckResult{
			SessionID:  sess.SessionID,
			ScenarioID: sess.ScenarioID,
			Passed:     passed,
			Message:    fmt.Sprintf("Lab status: %s", sess.Status),
			Checks: []CheckItem{
				{Name: "Lab environment ready", Passed: passed, Detail: sess.Status},
			},
		}, "")
	case "term_open":
		go a.openTerminal(ctx, str("termId"), str("sessionId"), str("env"))
	case "term_input":
		a.termMu.Lock()
		ts := a.terms[str("termId")]
		a.termMu.Unlock()
		if ts != nil {
			_, _ = io.WriteString(ts.stdin, str("data"))
		}
	case "term_resize":
		a.termMu.Lock()
		ts := a.terms[str("termId")]
		a.termMu.Unlock()
		if ts != nil {
			cols, _ := msg["cols"].(float64)
			rows, _ := msg["rows"].(float64)
			ts.sizes.Push(uint16(cols), uint16(rows))
		}
	case "term_close":
		a.termMu.Lock()
		ts := a.terms[str("termId")]
		a.termMu.Unlock()
		if ts != nil {
			ts.cancel()
		}
	case "heartbeat_ack":
		// no-op
	}
}

func (a *Agent) runConnection(ctx context.Context) error {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+a.token)
	headers.Set("X-Server-Id", a.serverID)
	headers.Set("X-Server-Capacity", strconv.Itoa(a.capacity))

	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second}
	conn, resp, err := dialer.DialContext(ctx, a.hubURL, headers)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		return fmt.Errorf("dial hub (http %d): %w", status, err)
	}

	a.wsMu.Lock()
	a.ws = conn
	a.connected = true
	a.wsMu.Unlock()
	a.logger.Info("connected to hub", "serverId", a.serverID, "hubUrl", a.hubURL)

	defer func() {
		a.wsMu.Lock()
		a.connected = false
		a.ws = nil
		a.wsMu.Unlock()
		_ = conn.Close()
	}()

	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Send initial heartbeat immediately, then every 20s
	sendHeartbeat := func() error {
		return a.writeJSON(map[string]any{
			"type":       "heartbeat",
			"serverId":   a.serverID,
			"activeLabs": a.countLabs(connCtx),
			"capacity":   a.capacity,
		})
	}
	if err := sendHeartbeat(); err != nil {
		return err
	}

	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-connCtx.Done():
				return
			case <-ticker.C:
				if err := sendHeartbeat(); err != nil {
					a.logger.Warn("heartbeat failed", "err", err)
					cancel()
					return
				}
			}
		}
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		go a.handleMessage(connCtx, data)
	}
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	hubURL := envOr("HUB_WS_URL", "wss://lab2.hungtran.dev/hub/agent/ws")
	serverID := envOr("SERVER_ID", "server-1")
	namespace := envOr("LAB_NAMESPACE", "glab-platform")
	capacity, _ := strconv.Atoi(envOr("SERVER_CAPACITY", "10"))
	if capacity <= 0 {
		capacity = 10
	}
	token := strings.TrimSpace(os.Getenv("SERVER_AGENT_TOKEN"))
	if token == "" {
		logger.Error("SERVER_AGENT_TOKEN is required")
		os.Exit(1)
	}

	restCfg, err := rest.InClusterConfig()
	if err != nil {
		logger.Error("failed to load in-cluster k8s config", "err", err)
		os.Exit(1)
	}
	cs, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		logger.Error("failed to create clientset", "err", err)
		os.Exit(1)
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		logger.Error("failed to create dynamic client", "err", err)
		os.Exit(1)
	}

	agent := &Agent{
		logger:    logger,
		restCfg:   restCfg,
		cs:        cs,
		dyn:       dyn,
		namespace: namespace,
		serverID:  serverID,
		capacity:  capacity,
		hubURL:    hubURL,
		token:     token,
		terms:     make(map[string]*termSession),
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Health endpoint on :8081
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		agent.wsMu.Lock()
		ok := agent.connected
		agent.wsMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"status":"ok","connected":%t,"serverId":%q}`, ok, serverID)
	})
	srv := &http.Server{Addr: ":8081", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("health server error", "err", err)
		}
	}()
	defer func() {
		shutCtx, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		_ = srv.Shutdown(shutCtx)
	}()

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := agent.runConnection(ctx)
		if ctx.Err() != nil {
			return
		}
		logger.Warn("hub connection closed, reconnecting", "err", err, "backoff", backoff.String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 15*time.Second {
			backoff = 15 * time.Second
		}
	}
}
