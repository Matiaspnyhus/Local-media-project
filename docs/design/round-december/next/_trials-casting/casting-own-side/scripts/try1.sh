#!/bin/bash
# Sets up my own copy of the server and asks it for things the way a TV would.
B=http://127.0.0.1:18391
W=/tmp/claude-0/s/468649698126/scratchpad/casting-own-side
J=$W/cookies.txt
H=(-H 'X-Requested-With: localmedia' -H 'Content-Type: application/json')
curl -s "$B/api/state"; echo
curl -s -c $J -b $J "${H[@]}" -X POST "$B/api/setup" -d "{\"name\":\"tester\",\"password\":\"a long test password\",\"folder\":\"$W/films/Films\"}"; echo
sleep 6
curl -s -b $J "$B/api/movies"; echo
