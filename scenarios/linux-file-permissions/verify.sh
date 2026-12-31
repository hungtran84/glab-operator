set -u
f=/home/student/app.conf
if [ ! -f "$f" ]; then echo "app.conf is missing"; exit 1; fi
mode=$(stat -c '%a' "$f")
owner=$(stat -c '%U' "$f")
if [ "$mode" = "600" ] && [ "$owner" = "student" ]; then
  echo "app.conf is owned by student with mode 600"
  exit 0
fi
echo "app.conf has mode $mode and owner $owner (expected 600 and student)"
exit 1
