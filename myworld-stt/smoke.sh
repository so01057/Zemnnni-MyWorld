#!/usr/bin/env bash
# myworld-stt 이미지를 띄워 받아쓰기 요청을 보내 본다. CI(.github/workflows/stt-image.yml)와 이미지를 빌드한 사람이 돌린다.
#   bash myworld-stt/smoke.sh <이미지 이름>
# 필요한 것: docker, curl, jq, ffmpeg(시험 음성을 만드는 데만 쓴다. opus·aac·mp3·vorbis 인코더가 있는 보통 빌드).
# 음성은 여기서 만든 2초짜리 신호음뿐이다. 사람의 음성을 쓰지 않는다. 받아 적은 글은 뜻이 없으니 모양만 본다.
# 보는 것
#   - k8s 와 같은 조건(root 아님, 읽기 전용 루트, 권한 없음, 메모리에 둔 /tmp)에서 뜨고 /health 가 200 이다
#   - webm, mp4, mp3, ogg(opus, vorbis), wav 를 받아 200 과 정해진 모양(text, duration, language)을 돌려준다
#   - 요청이 language 를 주면 그대로 쓴다
#   - 길이 상한(STT_MAX_AUDIO_SECONDS, 기본 200초)보다 긴 음성은 상한에서 끊긴다
#   - 오류 때의 답: file 이 없으면 400, 음성이 아니면 500
#   - 요청이 끝나면(실패해도) /tmp 에 아무것도 남지 않는다
#   - 로그에 올린 파일 이름과 파일 안의 태그가 없다
set -euo pipefail

IMAGE="${1:?사용법: bash myworld-stt/smoke.sh <이미지 이름>}"
PORT="${STT_SMOKE_PORT:-18080}"
NAME="myworld-stt-smoke-$$"
WORK="$(mktemp -d)"
# 로그에 나오면 안 되는 표시. 파일 이름과 파일 안의 제목 태그에 넣는다.
NAME_MARK="mwsttname7391"
TAG_MARK="mwstttag5824"
SECONDS_LONG=2
# 길이 상한 시험: 상한(이미지 기본값)보다 긴 신호음을 보낸다
MAX_SECONDS=200
OVER_SECONDS=240

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

fail() {
  echo "✗ $*" >&2
  echo "---- 컨테이너 로그 ----" >&2
  docker logs "$NAME" 2>&1 | tail -n 80 >&2 || true
  exit 1
}

echo "▶ 시험 음성 만들기 (${SECONDS_LONG}초 신호음)"
tone=(-hide_banner -loglevel error -f lavfi -i "sine=frequency=440:duration=${SECONDS_LONG}" -metadata "title=${TAG_MARK}")
ffmpeg "${tone[@]}" -c:a pcm_s16le "$WORK/${NAME_MARK}.wav"
ffmpeg "${tone[@]}" -c:a libopus "$WORK/${NAME_MARK}.webm"
ffmpeg "${tone[@]}" -c:a aac "$WORK/${NAME_MARK}.mp4"
ffmpeg "${tone[@]}" -c:a libmp3lame "$WORK/${NAME_MARK}.mp3"
ffmpeg "${tone[@]}" -c:a libopus "$WORK/${NAME_MARK}-opus.ogg"
ffmpeg "${tone[@]}" -c:a libvorbis "$WORK/${NAME_MARK}-vorbis.ogg"
ffmpeg -hide_banner -loglevel error -f lavfi -i "sine=frequency=440:duration=${OVER_SECONDS}" -c:a libopus -b:a 16k "$WORK/${NAME_MARK}-long.webm"
head -c 4096 /dev/urandom > "$WORK/${NAME_MARK}-noise.webm"

echo "▶ 컨테이너 띄우기 ($IMAGE)"
docker run -d --name "$NAME" \
  --label "myworld.checkout=$PWD" \
  --read-only --tmpfs /tmp:rw,noexec,nosuid,size=64m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges \
  -e "STT_THREADS=${STT_SMOKE_THREADS:-$(nproc)}" \
  -p "127.0.0.1:${PORT}:8080" \
  "$IMAGE" >/dev/null

base="http://127.0.0.1:${PORT}"
ready=""
for _ in $(seq 1 120); do
  if [ "$(docker inspect -f '{{.State.Running}}' "$NAME" 2>/dev/null)" != "true" ]; then fail "컨테이너가 떠 있지 않다"; fi
  if [ "$(curl -s -o /dev/null -w '%{http_code}' "$base/health" || true)" = "200" ]; then ready=1; break; fi
  sleep 1
done
[ -n "$ready" ] || fail "/health 가 120초 안에 200 이 되지 않았다"
[ "$(curl -s "$base/health")" = '{"status":"ok"}' ] || fail "/health 의 답이 {\"status\":\"ok\"} 가 아니다"
[ "$(docker exec "$NAME" id -u)" = "65532" ] || fail "root 가 아닌 사용자(65532)로 돌지 않는다"
echo "✓ /health 200, uid 65532, 읽기 전용 루트"

# 파일 하나를 보내고 답을 $WORK/body 에, 상태 코드를 표준 출력에 낸다
post() {
  curl -s -o "$WORK/body" -w '%{http_code}' --max-time 300 "$@" "$base/inference"
}
tmp_is_empty() {
  [ -z "$(docker exec "$NAME" ls -A /tmp)" ]
}

# plan 이 보내는 그대로다: file 과 response_format=verbose_json 뿐이다
for f in "${NAME_MARK}.wav" "${NAME_MARK}.webm" "${NAME_MARK}.mp4" "${NAME_MARK}.mp3" "${NAME_MARK}-opus.ogg" "${NAME_MARK}-vorbis.ogg"; do
  code="$(post -F "file=@$WORK/$f" -F response_format=verbose_json)"
  [ "$code" = "200" ] || fail "$f: 상태 코드 $code ($(head -c 300 "$WORK/body"))"
  jq -e --argjson want "$SECONDS_LONG" '
    (.text | type == "string")
    and (.duration | type == "number") and ((.duration - $want) | fabs < 0.3)
    and (.language == "korean")
    and (.task == "transcribe")
    and (.segments | type == "array")
    and (has("language_probabilities") | not)
  ' "$WORK/body" >/dev/null || fail "$f: 답의 모양이 다르다 ($(head -c 300 "$WORK/body"))"
  tmp_is_empty || fail "$f: 요청이 끝났는데 /tmp 에 파일이 남았다"
  echo "✓ $f → 200, duration $(jq -r .duration "$WORK/body")"
done

code="$(post -F "file=@$WORK/${NAME_MARK}.wav")"
[ "$code" = "200" ] || fail "기본 형식: 상태 코드 $code"
jq -e '(.text | type == "string") and (has("duration") | not)' "$WORK/body" >/dev/null || fail "기본 형식(json)의 답이 {\"text\": ...} 가 아니다"
echo "✓ response_format 없이 → 200, text 만"

code="$(post -F "file=@$WORK/${NAME_MARK}.wav" -F response_format=verbose_json -F language=en)"
[ "$code" = "200" ] || fail "language=en: 상태 코드 $code"
jq -e '.language == "english"' "$WORK/body" >/dev/null || fail "요청의 language 를 쓰지 않았다 ($(jq -c .language "$WORK/body"))"
echo "✓ language=en → 200, language english"

code="$(post -F "file=@$WORK/${NAME_MARK}-long.webm" -F response_format=verbose_json)"
[ "$code" = "200" ] || fail "긴 음성: 상태 코드 $code ($(head -c 300 "$WORK/body"))"
jq -e --argjson max "$MAX_SECONDS" '(.duration | type == "number") and ((.duration - $max) | fabs < 0.5)' "$WORK/body" >/dev/null \
  || fail "긴 음성(${OVER_SECONDS}초)의 duration 이 상한 ${MAX_SECONDS}초에서 끊기지 않았다 ($(jq -c .duration "$WORK/body"))"
tmp_is_empty || fail "긴 음성: 요청이 끝났는데 /tmp 에 파일이 남았다"
echo "✓ ${OVER_SECONDS}초 음성 → 200, duration $(jq -r .duration "$WORK/body") (상한 ${MAX_SECONDS}초)"

code="$(post -F response_format=verbose_json)"
[ "$code" = "400" ] || fail "file 없는 요청: 400 이 아니라 $code"
echo "✓ file 없음 → 400 ($(head -c 120 "$WORK/body"))"

code="$(post -F "file=@$WORK/${NAME_MARK}-noise.webm" -F response_format=verbose_json)"
[ "$code" = "500" ] || fail "음성이 아닌 파일: 500 이 아니라 $code"
jq -e '.error | type == "string"' "$WORK/body" >/dev/null || fail "음성이 아닌 파일: 답에 error 가 없다"
tmp_is_empty || fail "변환이 실패한 뒤 /tmp 에 파일이 남았다"
echo "✓ 음성이 아닌 파일 → 500 ($(head -c 120 "$WORK/body")), /tmp 비어 있음"

[ "$(curl -s -o /dev/null -w '%{http_code}' "$base/health")" = "200" ] || fail "요청 뒤 /health 가 200 이 아니다"

docker logs "$NAME" > "$WORK/logs" 2>&1
if grep -q -e "$NAME_MARK" -e "$TAG_MARK" "$WORK/logs"; then fail "로그에 올린 파일 이름이나 파일 안의 태그가 있다"; fi
echo "✓ 로그에 파일 이름·태그 없음 ($(wc -l < "$WORK/logs") 줄)"
echo "---- 컨테이너 로그 끝 20줄 (지어낸 신호음의 기록이다) ----"
tail -n 20 "$WORK/logs"
echo "✓ myworld-stt 스모크 통과"
