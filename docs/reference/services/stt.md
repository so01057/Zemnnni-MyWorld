# stt

어느 봇이든 받아쓰기 서비스(`myworld-stt`)를 건드리는 일을 시작하기 전에 읽는다. 새로 알게 된 사실은 이 문서에 PR로 더한다.

## 이 서비스는

- 음성을 글로 바꾼다. plan이 음성으로 일정을 추가할 때 클러스터 안에서 부른다(T-147). 음성은 클러스터 밖으로 나가지 않는다.
- 우리가 쓴 코드가 아니다. 오픈소스 [whisper.cpp](https://github.com/ggml-org/whisper.cpp)의 HTTP 서버(`examples/server`, 실행 파일 `whisper-server`)를 소스에서 빌드해 모델과 함께 이미지에 담는다. DB도 테이블도 없다.
- 폴더는 `myworld-stt/`다.

  | 파일 | 하는 일 |
  |---|---|
  | `Dockerfile` | ffmpeg, whisper-server, 모델을 단계별로 만들어 작은 실행 이미지에 담는다 |
  | `whisper-server.patch` | 서버 소스에 대는 패치(아래 "공식 서버와 다른 점") |
  | `entrypoint.sh` | 환경 변수를 서버 인자로 바꾼다 |
  | `MODELS.md` | 모델 후보의 이름과 sha256 표 |
  | `smoke.sh` | 이미지를 띄워 만든 신호음을 보내 본다 |
  | `cluster-check.sh` | 매니페스트를 임시 kind 클러스터에 올려 본다 |

- 매니페스트는 `k8s/35-stt.yaml`이고 포트는 `8080`이다. ingress도 gateway 라우트도 없다.
- 운영 서버에서 재 볼 이미지가 필요하면 PR에 `stt-image-artifact` 라벨을 붙인다(또는 `workflow_dispatch`의 `upload_image`). 통과한 이미지가 실행의 artifact `stt-image`로 하루 동안 남는다. 받은 뒤 `stt-image.tar.zst.sha256`으로 확인한다.
- CI는 `.github/workflows/stt-image.yml`이다. 이 폴더, 그 매니페스트, 워크플로가 바뀐 PR에서만 이미지를 빌드해 `smoke.sh`와 `cluster-check.sh`를 돌린다. 필수 check가 아니다. `npm run verify`는 이 폴더만 바뀌면 lint만 돈다(`scripts/verify-scope.mjs`의 `IMAGE_FOLDERS`). 이미지 빌드와 요청 시험은 verify에 없고 이 워크플로에만 있으므로, 이 폴더를 고친 PR은 `build-and-smoke`가 통과했는지 따로 본다.

## 고정한 것

| 무엇 | 값 | 어디 |
|---|---|---|
| whisper.cpp | 태그 `v1.9.6`, 커밋 `96ec4d9823e9d0211944172da35f9f29134af990` | `WHISPER_TAG`, `WHISPER_COMMIT` |
| ffmpeg | `8.1.4` 소스 묶음, sha256 `8155bdaf6640bfcec206d543a152832d1737a225eb64edf7d9e4f912f0f04bac` | `FFMPEG_VERSION`, `FFMPEG_SHA256` |
| 모델 저장소 | Hugging Face `ggerganov/whisper.cpp`의 커밋 `5359861c739e955e79d9a303bcbc70fb988958b1` | `MODEL_REPO_REVISION` |
| 모델 | 기본 `small-q5_1`(다국어 small의 양자화본). 후보와 sha256은 [`myworld-stt/MODELS.md`](../../../myworld-stt/MODELS.md) | `MODEL_NAME`, `MODEL_SHA256` |
| 바탕 이미지 | `debian:trixie-slim`의 digest. 값은 Dockerfile에만 적는다(Dependabot이 고치는 곳이 그 한 줄이다) | 첫 `FROM ... AS base`(다른 단계는 모두 이것을 물려받는다) |
| Dockerfile 문법 이미지 | `docker/dockerfile:1`의 digest. 값은 Dockerfile에만 적는다 | 첫 줄 `# syntax=` |

- whisper.cpp는 커밋으로 받고, 태그가 그 커밋을 가리키는지 빌드 때 확인한다. 다르면 빌드가 실패한다.
- ffmpeg와 모델은 받은 파일의 sha256이 다르면 빌드가 실패한다.
- 영어 전용(`.en`) 모델은 Dockerfile이 받지 않는다.
- `apt-get`이 받는 패키지(컴파일러, `libgomp1`, `libstdc++6`)는 버전을 고정하지 않아 빌드하는 날의 것이다. 바탕 digest가 고정돼 있고, 패키지까지 고정하면 보안 수정이 막힌다.
- 바탕 이미지는 Dependabot(`.github/dependabot.yml`)이 달마다 1일에 본다. 태그가 가리키는 digest가 바뀌었으면 Dockerfile의 digest를 올리는 PR을 연다. 바뀌지 않았으면 아무것도 열지 않는다.
  - 그 PR도 보통의 검증과 보안 점검을 거친다. 저절로 머지되지 않는다. `stt-image` 워크플로의 `build-and-smoke`가 통과했는지 본다.
  - 머지해도 운영은 바뀌지 않는다. 이미지를 다시 빌드해 아래 "올리는 순서"대로 올려야 들어간다.
  - Dependabot은 `FROM`에 바로 적은 이미지만 읽는다. 바탕을 `ARG`로 빼거나 다른 단계에 따로 적지 않는다(`scripts/deploy.test.mjs`가 본다).
  - 기다리지 않고 보려면 GitHub의 Insights > Dependency graph > Dependabot에서 `Check for updates`를 누른다.
- 문법 이미지는 Dependabot이 읽지 않는다. 새 Dockerfile 문법이나 그 이미지의 수정이 필요할 때 손으로 올린다: `docker buildx imagetools inspect docker/dockerfile:1`의 첫머리 `Digest`를 첫 줄에 적는다. 여러 CPU를 묶은 목록(index)의 digest이고, 아래 `Manifests`에 있는 CPU 하나의 digest가 아니다. 바탕 이미지를 손으로 올릴 때도 같은 방법이다.
- whisper.cpp를 올릴 때는 그 태그의 `examples/server/server.cpp`를 다시 읽고 아래 "규격"과 "남기지 않는 것"이 그대로인지 확인한 뒤, 패치를 새 소스에 맞춰 다시 만든다. 패치는 문맥이 한 줄이라도 다르면 빌드가 실패한다. 쓰는 법을 기억으로 적지 않는다: 인자와 응답은 태그마다 바뀐다(이 태그의 README에 있는 `-nc`는 서버에 없다).

### 이미지 안

- ffmpeg는 받는 형식만 켜서 빌드한다. 올라온 파일을 읽는 것이 ffmpeg라 읽을 수 있는 것을 줄였다.
  - 프로토콜은 `file`뿐이고 네트워크 기능이 없다. 재생 목록처럼 다른 파일이나 주소를 읽게 하는 형식(hls, concat)이 없다. 빌드가 이것을 확인한다.
  - 컨테이너: webm/mkv, mp4/m4a, mp3, ogg, wav, aac(ADTS), flac. 코덱: opus, vorbis, aac, mp3, flac, PCM. 영상 디코더는 없다.
  - 브라우저 녹음(Chrome·Firefox의 webm/opus와 ogg/opus, Safari의 mp4/aac)과 mp3, ogg, wav를 받는다. 다른 형식을 받아야 하면 Dockerfile의 `--enable-demuxer`, `--enable-decoder`, `--enable-parser`에 더하고 `smoke.sh`에 그 형식을 더한다.
- whisper-server는 `GGML_NATIVE=OFF`로 빌드한다. 빌드하는 기계의 CPU에 맞추지 않으므로 빌드한 곳과 돌리는 곳의 CPU가 달라도 된다. x86-64에서는 AVX2, FMA, F16C, BMI2까지 쓴다. AVX2가 없는 CPU에서는 뜨지 않는다.
- 실행 이미지에는 셸이 있다. 서버가 ffmpeg를 `std::system()`으로 부르기 때문이다.
- 사용자는 `65532`이고, 쓰는 곳은 임시 폴더(`/tmp`)뿐이다. 루트 파일시스템이 읽기 전용이어도 돈다.

## 환경 변수

| 변수 | 기본값 | 뜻 |
|---|---|---|
| `STT_PORT` | `8080` | 듣는 포트 |
| `STT_LANGUAGE` | `ko` | 받아쓰기에 쓰는 언어. `auto`는 자동 감지. 요청으로 바꿀 수 없다 |
| `STT_THREADS` | `4` | 받아쓰기 한 건이 쓰는 스레드 수 |
| `STT_MAX_AUDIO_SECONDS` | `200` | 변환할 때 두는 음성 길이의 상한(초). 1 이상의 숫자 |
| `STT_TMP_DIR` | `/tmp` | 변환 임시 파일 자리. 쓸 수 있어야 한다 |

숫자가 아닌 값이나 쓸 수 없는 임시 폴더면 `entrypoint.sh`가 한 줄을 찍고 1로 끝난다. 뜰 때 모델 이름, 언어, 스레드 수, 길이 상한을 한 줄 찍는다. k8s의 값은 `k8s/35-stt.yaml`에 있다(`STT_THREADS`는 `limits.cpu`와 같게 둔다).

## 규격

`v1.9.6`의 `examples/server/server.cpp`에서 확인한 것이다. `smoke.sh`가 CI에서 같은 것을 본다.

### `POST /inference`

- multipart 요청이다.

  | 칸 | |
  |---|---|
  | `file` | 음성. 꼭 있어야 한다. 파일 이름과 Content-Type은 보지 않는다(ffmpeg가 내용으로 형식을 안다) |
  | `response_format` | `verbose_json`을 보낸다. 길이(`duration`)는 이 형식에만 있다. 없으면 `json`이다 |

  서버가 읽는 칸은 이 둘뿐이고 plan이 보내는 것도 이 둘이다. 원래 서버가 받던 다른 칸(`language`, `prompt`, `temperature`, `translate`, `debug_mode` 등)은 보내도 오류가 아니고, 값을 읽지 않으며, 늘 서버가 정해 둔 값으로 돈다. 언어는 `STT_LANGUAGE`다.

- 답 `200`, `application/json` (`verbose_json`):

  ```json
  {
    "task": "transcribe",
    "language": "korean",
    "duration": 12.5,
    "text": " 첫 구간\n 둘째 구간\n",
    "segments": [{"id": 0, "text": " 첫 구간", "start": 0.0, "end": 6.2, "tokens": [], "words": [], "temperature": 0.0, "avg_logprob": -0.3, "no_speech_prob": 0.01}]
  }
  ```

  - `duration`은 초(소수)다. ffmpeg로 바꾼 뒤의 소리 길이(표본 수 ÷ 16000)다. plan은 음성 길이를 이 값으로 다시 본다.
  - `text`는 구간을 이어 붙인 것이다. 구간마다 끝에 줄바꿈이 붙고 앞에 빈칸이 있을 수 있다. 부르는 쪽이 다듬는다.
  - `language`는 쓴 언어의 영어 이름이다(`korean`, `english`).
  - 소리가 없거나 말이 아니면 빈 글이나 뜻 없는 글이 올 수 있다.
  - `response_format`이 `json`이면 `{"text": "..."}`뿐이다. `text`, `srt`, `vtt`도 있고 길이가 없다.

- 오류

  | 때 | 답 |
  |---|---|
  | `file` 칸이 없다 | `400`, `text/plain`, `Invalid request` |
  | 음성이 아니거나 받지 않는 형식이다 | `500`, `{"error":"FFmpeg conversion failed."}` |
  | 받아쓰기가 실패했다 | `500`, `{"error":"failed to process audio"}` |
  | 없는 경로 | `404`, `text/plain` |

  부르는 쪽은 2xx가 아니면 실패로 본다.

- 한 번에 하나만 받아쓴다. 서버가 `/inference` 전체를 뮤텍스 하나로 감싸고, `--processors`는 1로 고정했다. 겹친 요청은 앞의 것이 끝나기를 기다린다. 기다리는 요청의 본문은 그동안 메모리에 있다.
- 부르는 쪽이 연결을 끊으면 서버도 그 받아쓰기를 멈춘다. 서버의 읽기와 쓰기 제한 시간은 600초로 고정이다(바꾸는 인자가 없다). plan의 제한 시간이 그보다 짧다.
- 변환할 때 음성 길이에 상한을 둔다(`STT_MAX_AUDIO_SECONDS`, 기본 200초). 그보다 긴 음성은 앞부분만 받아쓰고, `duration`도 상한에서 끊긴 값이다. 오류가 아니라 200이다. plan이 받는 길이(3분)보다 조금 길게 두었으므로, plan은 `duration`이 3분을 넘으면 너무 긴 음성으로 본다.
- 본문 크기의 상한은 서버에 없다. 받는 크기와 길이는 plan이 먼저 막는다.

### `GET /health`

`200`, `{"status":"ok"}`. 음성을 쓰지 않고 받아쓰기 뮤텍스를 잡지 않아, 받아쓰기 중에도 답한다. 모델을 다 읽기 전에는 포트가 열리지 않는다. k8s의 probe가 이것을 쓴다.

### 그 밖의 경로

`GET /`(안내 페이지)가 서버에 남아 있다. plan은 쓰지 않는다. `POST /load`(모델 파일 바꾸기)는 패치로 없애 `404`다. 모델은 이미지에 든 것뿐이다.

### 공식 서버와 다른 점

`whisper-server.patch`가 바꾼 것이다.

1. 올린 파일 이름을 로그에 찍지 않는다. 원래는 요청마다 stdout과 stderr에 네 번 찍는다. 고정된 이름 `upload`가 대신 찍힌다.
2. ffmpeg를 `-nostdin -hide_banner -loglevel error -vn`으로 부른다. 원래는 ffmpeg가 입력 정보(파일 안의 제목 같은 태그)를 로그에 찍는다.
3. 변환이 실패하면 임시 파일을 지운다. 원래는 올린 파일이 임시 폴더에 남는다.
4. 변환할 때 음성 길이에 상한을 둔다(ffmpeg의 `-t`). 원래는 상한이 없다.
5. `response_format=verbose_json`만으로는 토큰 시각을 켜지 않는다. 원래는 켜지고, 그러면 서버가 구간을 60자마다 끊어 한국어 낱말 안에 줄바꿈이 들어간다. 그래서 `segments[].words`에 `start`, `end`가 없다.
6. 요청에서 `file`과 `response_format`만 읽는다. 원래는 서른 개가 넘는 칸으로 받아쓰기 설정을 바꿀 수 있고, 그 가운데 `debug_mode`는 작업 폴더에 파일을 쓰려 한다.
7. `POST /load`를 없앤다. 원래는 요청으로 모델 파일을 바꿀 수 있고, 잘못 부르면 서버가 준비 안 됨으로 남거나 끝난다. 안내 페이지에서도 `/load`와 읽지 않는 칸을 뺐다.

패치가 아닌 인자로 바꾼 것: `--convert`(ffmpeg 변환), `--no-language-probabilities`(원래는 `verbose_json`마다 언어 확률을 내려고 인코더를 한 번 더 돌린다. 그래서 답에 `detected_language`, `language_probabilities`가 없다).

## 남기지 않는 것

음성과 받아 적은 글을 디스크와 로그에 남기지 않는다.

- **로그**: 받아 적은 글은 서버가 찍지 않는다(찍는 길은 `--print-realtime`뿐이고 쓰지 않으며, 요청으로 켤 수 없다). 올린 파일 이름과 파일 안의 태그는 위 패치 1, 2로 막았고, 요청이 보낸 글이 로그에 가는 다른 칸은 읽지 않는다(패치 6). 요청마다 남는 것은 소리 길이(초), 스레드 수, 언어다. ffmpeg가 실패하면 그 오류 줄이 남는다(임시 파일의 경로와 오류 까닭).
- **디스크**: 서버는 변환할 때 올라온 파일과 16kHz WAV를 임시 폴더에 쓴다. k8s에서는 그 자리가 메모리에 둔 `emptyDir`(`/tmp`)이고, 루트 파일시스템은 읽기 전용이다. 요청이 끝나면 성공이든 실패든 지워진다(실패 때는 패치 3).
- 변환 도중 컨테이너가 죽으면 임시 파일이 `emptyDir`에 남을 수 있다(`emptyDir`는 컨테이너가 다시 떠도 그대로다). `entrypoint.sh`가 뜰 때 지우고, 파드가 사라지면 메모리와 함께 사라진다.
- `smoke.sh`가 이것을 본다: 파일 이름, 태그, 읽지 않는 칸에 넣은 표시가 로그에 없는지, 성공한 요청과 실패한 요청 뒤에 `/tmp`가 비어 있는지.

시험에는 만든 신호음만 쓴다. 사람의 음성을 저장소와 CI에 넣지 않는다.

## 닿는 길

- Service `myworld-stt-service:8080`은 ClusterIP뿐이다. ingress도 gateway 라우트도 없다.
- NetworkPolicy `myworld-stt-plan-only`가 받아쓰기 파드만 고른다.
  - 들어오는 것: `app: myworld-plan` 파드에서 8080으로만.
  - 나가는 것: 모두 막는다(DNS 포함). 이미지에 모델이 들어 있어 받을 것이 없다.
  - 이 네임스페이스의 NetworkPolicy는 이것 하나다. 다른 파드를 고르지 않으므로 다른 서비스의 통신은 그대로다.
  - kubelet의 probe는 노드에서 오므로 걸리지 않는다.
- 정책은 클러스터의 NetworkPolicy 기능이 켜져 있어야 듣는다(k3s는 기본으로 켜져 있고 `--disable-network-policy`로 꺼진다). 처음 올릴 때 plan이 아닌 파드에서 닿지 않는지 직접 본다(아래 "올리는 순서").
- 파드에는 서비스 어카운트 토큰과 다른 서비스 주소가 든 환경 변수가 없다. root가 아니고, 권한을 모두 내렸고(`capabilities.drop: ALL`, `seccompProfile: RuntimeDefault`, `allowPrivilegeEscalation: false`), 루트 파일시스템은 읽기 전용이다.
- `cluster-check.sh`가 CI의 kind 클러스터에서 이것을 본다: plan 라벨의 파드는 닿고 다른 파드는 닿지 못하는지, 받아쓰기 파드가 밖으로 나가지 못하는지.

## plan의 설정 자리

plan(T-147a)이 읽는 값이다. 이 서비스가 아니라 plan의 Deployment(`k8s/21-plan-backend.yaml`)에 있다. 뜻과 기본값은 [plan.md](plan.md)를 따른다.

| 변수 | 어디서 | 값 |
|---|---|---|
| `PLAN_STT_URL` | ConfigMap `myworld-plan-config` | `http://myworld-stt-service:8080/inference` (주소 전체) |
| `PLAN_EXTRACT_MODEL` | ConfigMap `myworld-plan-config` | `claude-sonnet-5-6` |
| `PLAN_ANTHROPIC_API_KEY` | Secret `myworld-plan-extract-secret` | 서버에만 둔다 |
| `PLAN_EXTRACT_USER_IDS` | Secret `myworld-plan-extract-secret` | 서버에만 둔다 |

넷 다 optional이다. Secret이나 키가 없어도 plan 파드는 지금처럼 뜨고, 그 기능만 꺼진다. `k8s/01-secrets.example.yaml`에는 빈 값의 예만 있다.

## 모델을 바꾸는 법

1. [`myworld-stt/MODELS.md`](../../../myworld-stt/MODELS.md)의 표에서 이름과 sha256을 고른다. 표에 없는 모델은 그 문서의 "표에 모델을 더할 때"대로 먼저 더한다.
2. 시험 삼아 빌드할 때는 인자로 준다.

   ```bash
   docker build -f myworld-stt/Dockerfile -t ghcr.io/so01057/myworld-stt:latest \
     --build-arg MODEL_NAME=<이름> --build-arg MODEL_SHA256=<sha256> .
   bash myworld-stt/smoke.sh ghcr.io/so01057/myworld-stt:latest
   ```

   `k8s/deploy.sh`로는 `--only myworld-stt --build-arg MODEL_NAME=<이름> --build-arg MODEL_SHA256=<sha256>`이다. `--build-arg`는 `--only`로 이미지 하나만 고를 때만 받는다. `--only`에 모르는 이름이 있으면 아무것도 하지 않고 아는 이름을 보여 준 뒤 실패한다. 메모리가 적은 기계에서는 `--build-arg BUILD_JOBS=<수>`로 컴파일 수를 줄인다.
3. 운영에 쓰는 모델을 바꿀 때는 PR 하나에서 함께 고친다.
   - `myworld-stt/Dockerfile`의 `MODEL_NAME`, `MODEL_SHA256` 기본값
   - `k8s/35-stt.yaml`의 `resources`(메모리는 모델, 받아쓰기 버퍼, 올라온 파일, `/tmp`를 모두 담아야 한다), `STT_THREADS`(`limits.cpu`와 같게), `/tmp`의 `sizeLimit`, 필요하면 `startupProbe`
   - 이 문서의 "고정한 것" 표와 `MODELS.md`의 "(기본값)" 표시

   기본값을 저장소에 두는 까닭: 인자 없이 빌드해도(`deploy.sh --remote ... --apply`) 운영과 같은 모델이 들어간다.
4. 서버에서 잰 값과 서버 사양은 저장소, PR, 커밋에 적지 않는다. 매니페스트에는 정한 값만 둔다.

## 올리는 순서

운영 반영은 myworld-ops가 하고, 롤아웃 앞에서 주인에게 확인한다([`myworld-deploy` 스킬](../../../.claude/skills/myworld-deploy/SKILL.md)).

1. 이미지를 빌드해 서버에 넣는다: `./k8s/deploy.sh --remote myworld-srv --only myworld-stt`. 모델을 받으므로 처음에는 오래 걸린다.
2. `k8s/35-stt.yaml`을 적용한다. `deploy.sh --apply`는 다른 서비스 뒤에 적용하고 준비되기를 기다린다. 이미지를 넣지 않은 클러스터에서는 파드가 뜨지 못한다(`imagePullPolicy: Never`). 그때는 경고를 찍고 나머지를 이어서 적용한 뒤 맨 끝에 실패로 끝난다. plan은 이 서비스 없이도 뜬다.
3. 확인한다. 음성을 보내지 않고 볼 수 있는 것부터 본다.
   - 파드가 준비됐고 다시 뜨지 않는다. 첫 줄 로그의 `model=`이 넣으려던 모델이다.
   - plan이 아닌 파드에서는 `myworld-stt-service:8080`에 닿지 않고, plan 파드에서는 `/health`가 200이다.
   - 받아쓰기 파드에서 밖으로 나가는 연결이 되지 않는다.
4. plan 쪽은 ConfigMap(`k8s/02-configmaps.yaml`)과 `k8s/21-plan-backend.yaml`을 적용하면 설정 자리가 생긴다. plan은 모르는 환경 변수를 무시하므로 T-147a보다 먼저 나가도 그대로 돈다. 기능은 Secret `myworld-plan-extract-secret`을 서버에서 만든 뒤 plan을 다시 띄워야 켜진다.
5. 실제 받아쓰기는 지어낸 음성으로만 확인한다.

되돌리기: `kubectl -n myworld delete -f k8s/35-stt.yaml`(Deployment, Service, NetworkPolicy). plan은 음성으로 일정 추가만 실패하고 나머지는 그대로다. 남는 데이터가 없다.

## 열린 과제

- `build-and-smoke`는 필수 check가 아니라서 실패해도 `verify`가 통과하면 자동 머지가 막히지 않는다. 이 폴더를 고친 PR은 verifier가 그 결과를 직접 본다.
