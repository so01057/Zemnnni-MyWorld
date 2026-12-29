#!/bin/sh
# myworld-stt 시작 스크립트. 환경 변수를 whisper-server 인자로 바꾼다.
#   STT_PORT      듣는 포트 (기본 8080)
#   STT_LANGUAGE  요청이 language 를 주지 않을 때 쓰는 언어 (기본 ko, auto 는 자동 감지)
#   STT_THREADS   받아쓰기 한 건이 쓰는 스레드 수 (기본 4)
#   STT_MAX_AUDIO_SECONDS  변환할 때 두는 음성 길이의 상한, 초 (기본 200). 그 뒤는 버린다
#   STT_TMP_DIR   변환 임시 파일 자리 (기본 /tmp). 쓸 수 있어야 한다
# 받아쓰기는 한 번에 하나다: 서버가 /inference 를 뮤텍스 하나로 감싸고(examples/server/server.cpp), --processors 는 1 로 고정한다.
# 서버는 모르는 인자나 숫자가 아닌 값을 받으면 사용법을 찍고 0 으로 끝난다. 그래서 여기서 먼저 걸러 1 로 끝낸다.
set -eu

port="${STT_PORT:-8080}"
language="${STT_LANGUAGE:-ko}"
threads="${STT_THREADS:-4}"
tmp_dir="${STT_TMP_DIR:-/tmp}"
max_seconds="${STT_MAX_AUDIO_SECONDS:-200}"

is_number() { case "$1" in ''|*[!0-9]*) return 1 ;; *) return 0 ;; esac; }
is_number "$port" || { echo "myworld-stt: STT_PORT 는 숫자여야 한다" >&2; exit 1; }
is_number "$threads" && [ "$threads" -ge 1 ] || { echo "myworld-stt: STT_THREADS 는 1 이상의 숫자여야 한다" >&2; exit 1; }
is_number "$max_seconds" && [ "${#max_seconds}" -le 6 ] && [ "$max_seconds" -ge 1 ] || { echo "myworld-stt: STT_MAX_AUDIO_SECONDS 는 1 이상의 숫자여야 한다" >&2; exit 1; }
# 서버(패치)가 ffmpeg 를 부를 때 이 값을 읽는다
export STT_MAX_AUDIO_SECONDS="$max_seconds"
case "$language" in ''|*[!a-z]*) echo "myworld-stt: STT_LANGUAGE 는 ko, en 같은 언어 코드나 auto 여야 한다" >&2; exit 1 ;; esac
[ -d "$tmp_dir" ] && [ -w "$tmp_dir" ] || { echo "myworld-stt: STT_TMP_DIR 에 쓸 수 없다" >&2; exit 1; }

# 변환 도중 컨테이너가 죽으면 임시 파일이 남는다(emptyDir 는 컨테이너가 다시 떠도 그대로다). 뜰 때 지운다.
rm -f "$tmp_dir"/whisper-server-* 2>/dev/null || true

echo "myworld-stt: model=$(cat /models/MODEL 2>/dev/null || echo unknown) language=$language threads=$threads max_audio_seconds=$max_seconds port=$port"

exec /usr/local/bin/whisper-server \
  --host 0.0.0.0 --port "$port" \
  --model /models/ggml-model.bin \
  --language "$language" \
  --threads "$threads" --processors 1 \
  --convert --tmp-dir "$tmp_dir" \
  --no-language-probabilities
