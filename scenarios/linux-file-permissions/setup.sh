#!/bin/bash
set -e
cd /home/student
printf 'db_password=change-me\nlisten=0.0.0.0\n' > app.conf
chmod 666 app.conf
