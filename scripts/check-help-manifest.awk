BEGIN { FS = "\t" }
/^#/ || /^$/ { next }
NF != 2 || $1 !~ /^[a-z0-9][a-z0-9-]*\.txt$/ || $2 !~ /[^[:space:]]/ || seen[$1]++ {
  print "invalid or duplicate help snapshot at line " NR
  bad = 1
}
{ count++ }
END {
  if (!count) print "empty help snapshot manifest"
  if (bad || !count) exit 1
}
