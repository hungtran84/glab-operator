#!/bin/bash
cat > /home/student/.cpu-hog.sh <<'EOF'
#!/bin/bash
# cpu-hog
while true; do :; done
EOF
chmod 755 /home/student/.cpu-hog.sh
nohup /home/student/.cpu-hog.sh >/dev/null 2>&1 &
