set -u
sel=$(psql -d lab -tAc "SELECT has_table_privilege('reporter','orders','SELECT')")
ins=$(psql -d lab -tAc "SELECT has_table_privilege('reporter','orders','INSERT')")
upd=$(psql -d lab -tAc "SELECT has_table_privilege('reporter','orders','UPDATE')")
del=$(psql -d lab -tAc "SELECT has_table_privilege('reporter','orders','DELETE')")
if [ "$sel" = "t" ] && [ "$ins" = "f" ] && [ "$upd" = "f" ] && [ "$del" = "f" ]; then
  echo "reporter can SELECT orders and cannot modify it"
  exit 0
fi
echo "reporter privileges on orders: SELECT=$sel INSERT=$ins UPDATE=$upd DELETE=$del (expected SELECT only)"
exit 1
