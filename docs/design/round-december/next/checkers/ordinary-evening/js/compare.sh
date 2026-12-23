#!/bin/bash
O=/tmp/claude-0/s/468649698126/scratchpad/ordinary-evening
cd $O/js
for round in 1 2 3; do for f in Aunt Bell Cold; do for p in 18952 18951; do echo "round $round $(date -u +%T) load $(cut -d' ' -f1 /proc/loadavg)"; timeout 120 node timing.cjs $p jumps $f 1 0.6,0.1,0.8,0.3,0.95,0.5; done; done; done
echo finished $(date -u +%T)
