#!/bin/sh
# Dev only: starts ClamAV's scanner daemon (container g1clamav, port 3310 on g1net) for KYB uploads.
# Then add CLAMAV_ADDR=g1clamav:3310 to backend/.env and restart the dev servers. Without it, dev
# accepts documents unscanned (marked "not scanned" in the console); outside dev the servers won't
# start without a scanner.
# The first start downloads the virus signatures (about 250 MB) into the g1clamdb volume and takes a
# few minutes before clamd answers. The image updates them itself every two hours.
set -e
if [ -z "$(docker ps -q -f name=^g1clamav$)" ]; then
  docker rm -f g1clamav >/dev/null 2>&1 || true
  docker run -d --name g1clamav --network g1net -v g1clamdb:/var/lib/clamav clamav/clamav:1.5.5 >/dev/null
fi
printf 'waiting for clamd'
for i in $(seq 1 120); do
  if docker exec g1clamav clamdscan --ping 1 >/dev/null 2>&1; then echo; echo "ok - clamd up at g1clamav:3310"; exit 0; fi
  printf '.'; sleep 5
done
echo; echo "clamd didn't answer within 10 minutes; see docker logs g1clamav"; exit 1
