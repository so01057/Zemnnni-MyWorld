# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# myworld-stt: 음성을 글로 바꾸는 서비스. whisper.cpp 의 HTTP 서버(whisper-server)를 소스에서 빌드해 모델과 함께 담는다.
# 빌드 컨텍스트는 저장소 루트다 (k8s/deploy.sh 가 모든 이미지를 그렇게 빌드한다).
#   docker build -f myworld-stt/Dockerfile -t myworld-stt .
#   모델을 바꿔 빌드: --build-arg MODEL_NAME=<이름> --build-arg MODEL_SHA256=<sha256>   (값은 myworld-stt/MODELS.md 의 표)
#   메모리가 적은 기계에서: --build-arg BUILD_JOBS=<동시에 돌릴 컴파일 수>   (기본은 CPU 수)
# 규격, 남기지 않는 것, 모델을 바꾸는 법은 docs/reference/services/stt.md.
#
# 고정한 것. 바꿀 때는 값과 해시를 함께 바꾼다.
#   whisper.cpp  태그 v1.9.6 과 그 태그가 가리키는 커밋. 커밋으로 받고, 태그가 그 커밋을 가리키는지 빌드 때 확인한다.
#   ffmpeg       8.1.4 소스 묶음의 sha256. 필요한 형식만 켜서 빌드한다(아래 ffmpeg 단계).
#   모델         Hugging Face ggerganov/whisper.cpp 저장소의 커밋과 파일의 sha256.
#   바탕 이미지  아래 첫 FROM(base)의 digest. 모든 단계(빌드, 모델, 실행)가 이것 하나를 물려받는다. 올리는 법은 stt.md "고정한 것".
#                달마다 Dependabot(.github/dependabot.yml)이 새 digest 를 PR로 올린다. FROM 에 바로 적은 값만 읽으므로 ARG 로 빼지 않는다.
#   문법 이미지  첫 줄 syntax 의 digest. Dependabot 이 읽지 않으므로 손으로 올린다.
# apt 패키지는 버전을 고정하지 않는다. 바탕 digest 가 고정돼 있고, 패키지까지 고정하면 보안 수정이 막힌다.

FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979 AS base

FROM base AS toolchain
RUN apt-get update \
    && apt-get install -y --no-install-recommends build-essential ca-certificates cmake curl git nasm pkg-config xz-utils \
    && rm -rf /var/lib/apt/lists/*

# ---- ffmpeg: 받는 형식만 켠 작은 빌드 ----
# 올라온 파일을 읽는 것이 ffmpeg 이라 읽을 수 있는 것을 줄인다.
#   - 프로토콜은 file 뿐이고 네트워크를 끈다. 재생 목록(hls, concat)처럼 다른 파일이나 주소를 읽게 하는 형식은 들어 있지 않다.
#   - 컨테이너: webm/mkv(matroska), mp4/m4a(mov), mp3, ogg, wav, aac(ADTS), flac
#   - 코덱: opus, vorbis, aac, mp3, flac, PCM. 영상 디코더는 없다(서버가 -vn 으로 영상을 건너뛴다).
#   - 쓰는 것은 16kHz PCM WAV 하나다.
FROM toolchain AS ffmpeg
ARG FFMPEG_VERSION=8.1.4
ARG FFMPEG_SHA256=8155bdaf6640bfcec206d543a152832d1737a225eb64edf7d9e4f912f0f04bac
ARG BUILD_JOBS=
WORKDIR /src
RUN curl -fsSL --retry 3 -o /tmp/ffmpeg.tar.xz "https://ffmpeg.org/releases/ffmpeg-${FFMPEG_VERSION}.tar.xz" \
    && echo "${FFMPEG_SHA256}  /tmp/ffmpeg.tar.xz" | sha256sum -c - \
    && tar -xJf /tmp/ffmpeg.tar.xz --strip-components=1 \
    && rm /tmp/ffmpeg.tar.xz
RUN ./configure --prefix=/opt/ffmpeg \
      --disable-everything --disable-autodetect --disable-network \
      --disable-doc --disable-debug --disable-ffplay --disable-ffprobe \
      --enable-static --disable-shared \
      --enable-protocol=file \
      --enable-demuxer=matroska,mov,mp3,ogg,wav,aac,flac \
      --enable-parser=opus,vorbis,aac,mpegaudio,flac \
      --enable-decoder=opus,vorbis,aac,mp3,mp3float,flac,pcm_s16le,pcm_s24le,pcm_s32le,pcm_f32le,pcm_u8,pcm_alaw,pcm_mulaw \
      --enable-muxer=wav --enable-encoder=pcm_s16le \
      --enable-filter=aresample,aformat,anull,atrim \
    && make -j"${BUILD_JOBS:-$(nproc)}" \
    && make install \
    && /opt/ffmpeg/bin/ffmpeg -hide_banner -protocols | tee /tmp/protocols.txt \
    && ! grep -Eq '^ *(http|https|tcp|udp|tls|rtmp|ftp|concat|pipe)$' /tmp/protocols.txt

# ---- whisper-server ----
FROM toolchain AS whisper
ARG WHISPER_TAG=v1.9.6
ARG WHISPER_COMMIT=96ec4d9823e9d0211944172da35f9f29134af990
ARG BUILD_JOBS=
WORKDIR /src
RUN git init -q . \
    && git remote add origin https://github.com/ggml-org/whisper.cpp.git \
    && git fetch -q --depth 1 origin "${WHISPER_COMMIT}" \
    && git checkout -q FETCH_HEAD \
    && test "$(git rev-parse HEAD)" = "${WHISPER_COMMIT}" \
    && tag_commit="$(git ls-remote origin "refs/tags/${WHISPER_TAG}^{}" | cut -f1)" \
    && { test "${tag_commit}" = "${WHISPER_COMMIT}" || { echo "태그 ${WHISPER_TAG} 가 가리키는 커밋(${tag_commit})이 고정한 커밋과 다르다" >&2; exit 1; }; }
# 로그에 파일 이름과 ffmpeg 의 입력 정보를 찍지 않게 하고, 변환이 실패해도 임시 파일을 지우게 하고, 변환할 때 음성 길이에 상한을 둔다.
# plan 이 쓰는 길만 남긴다: POST /load 를 없애고, 요청에서는 file 과 response_format 만 읽는다.
# git apply 는 문맥이 한 줄이라도 다르면 실패한다. whisper.cpp 를 올릴 때 패치를 새 소스에 맞춰 다시 만든다.
COPY myworld-stt/whisper-server.patch /tmp/whisper-server.patch
RUN git apply --verbose /tmp/whisper-server.patch
# GGML_NATIVE=OFF: 빌드하는 기계의 CPU 에 맞추지 않는다. x86-64 에서는 AVX2·FMA·F16C·BMI2 까지 쓴다(AVX512 는 쓰지 않는다).
# 빌드한 곳과 돌리는 곳의 CPU 가 달라도 되지만, AVX2 가 없는 x86 CPU 에서는 뜨지 않는다.
RUN cmake -B build \
      -DCMAKE_BUILD_TYPE=Release \
      -DBUILD_SHARED_LIBS=OFF \
      -DGGML_NATIVE=OFF \
      -DGGML_CCACHE=OFF \
      -DWHISPER_BUILD_TESTS=OFF \
      -DWHISPER_BUILD_EXAMPLES=ON \
      -DWHISPER_BUILD_SERVER=ON \
      -DWHISPER_SDL2=OFF \
    && cmake --build build --target whisper-server -j"${BUILD_JOBS:-$(nproc)}" \
    && strip build/bin/whisper-server

# ---- 모델 ----
# 한국어가 되는 다국어 모델만 쓴다. 이름과 sha256 은 myworld-stt/MODELS.md 의 표에서 고른다.
FROM base AS model
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
ARG MODEL_REPO_REVISION=5359861c739e955e79d9a303bcbc70fb988958b1
ARG MODEL_NAME=small-q5_1
ARG MODEL_SHA256=ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb
RUN case "${MODEL_NAME}" in *.en|*.en-*) echo "영어 전용 모델(${MODEL_NAME})은 쓰지 않는다" >&2; exit 1 ;; esac \
    && mkdir /models \
    && curl -fsSL --retry 3 -o /models/ggml-model.bin \
      "https://huggingface.co/ggerganov/whisper.cpp/resolve/${MODEL_REPO_REVISION}/ggml-${MODEL_NAME}.bin" \
    && echo "${MODEL_SHA256}  /models/ggml-model.bin" | sha256sum -c - \
    && echo "${MODEL_NAME}" > /models/MODEL \
    && chmod 0444 /models/ggml-model.bin /models/MODEL

# ---- 실행 이미지 ----
# 셸이 있어야 한다: 서버가 ffmpeg 를 std::system() 으로 부른다.
FROM base
RUN apt-get update \
    && apt-get install -y --no-install-recommends libgomp1 libstdc++6 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=ffmpeg /opt/ffmpeg/bin/ffmpeg /usr/local/bin/ffmpeg
COPY --from=whisper /src/build/bin/whisper-server /usr/local/bin/whisper-server
COPY --from=model /models /models
COPY --chmod=0555 myworld-stt/entrypoint.sh /usr/local/bin/stt-entrypoint
# 서버는 작업 폴더 아래 examples/server/public 을 정적 파일로 연다. 빈 폴더에서 돌려 열 것이 없게 한다.
WORKDIR /srv
ENV STT_PORT=8080 \
    STT_LANGUAGE=ko \
    STT_THREADS=4 \
    STT_MAX_AUDIO_SECONDS=200 \
    STT_TMP_DIR=/tmp
EXPOSE 8080
# 숫자 UID여야 k8s runAsNonRoot 가 사용자를 확인할 수 있다
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/stt-entrypoint"]
