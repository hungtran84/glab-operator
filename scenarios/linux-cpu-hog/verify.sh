set -u
if ps -eo pid,args | grep -v grep | grep -q '/home/student/[.]cpu-hog[.]sh'; then
  echo "the cpu-hog process is still running"
  exit 1
fi
echo "the cpu-hog process is stopped"
exit 0
