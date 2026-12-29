# myworld-stt 모델 표

이미지에 넣는 whisper 모델(ggml)의 후보다. 한국어가 되는 다국어 모델만 적는다. 영어 전용(`.en`) 모델은 쓰지 않고, Dockerfile도 받지 않는다.

- 받는 곳: Hugging Face `ggerganov/whisper.cpp` 저장소의 커밋 `5359861c739e955e79d9a303bcbc70fb988958b1` (Dockerfile의 `MODEL_REPO_REVISION`). whisper.cpp의 `models/download-ggml-model.sh`가 받는 곳과 같은 저장소다.
- 파일 이름은 `ggml-<이름>.bin`이다.
- sha256은 2026-12-29에 파일을 내려받아 직접 셈한 값이고, 그 저장소가 파일마다 적어 둔 sha256(LFS oid)과 모두 같았다.
- 빌드는 받은 파일의 sha256이 `MODEL_SHA256`과 다르면 실패한다.

| 이름 (`MODEL_NAME`) | 크기(바이트) | sha256 (`MODEL_SHA256`) |
|---|---|---|
| `small` (기본값) | 487601967 | `1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b` |
| `small-q5_1` | 190085487 | `ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb` |
| `small-q8_0` | 264464607 | `49c8fb02b65e6049d5fa6c04f81f53b867b5ec9540406812c643f177317f779f` |
| `medium` | 1533763059 | `6c14d5adee5f86394037b4e4e8b59f1673b6cee10e3cf0b11bbdbee79c156208` |
| `medium-q5_0` | 539212467 | `19fea4b380c3a618ec4723c3eef2eb785ffba0d0538cf43f8f235e7b3b34220f` |
| `medium-q8_0` | 823369779 | `42a1ffcbe4167d224232443396968db4d02d4e8e87e213d3ee2e03095dea6502` |
| `large-v3-turbo` | 1624555275 | `1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69` |
| `large-v3-turbo-q5_0` | 574041195 | `394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2` |
| `large-v3-turbo-q8_0` | 874188075 | `317eb69c11673c9de1e1f0d459b253999804ec71ac4c23c17ecf5fbe24e259a1` |

`q5_0`, `q5_1`, `q8_0`은 가중치를 줄여 담은 것(양자화본)이다. 파일과 메모리가 작아지는 대신 정확도가 조금 떨어질 수 있다.

바꿔 빌드하는 법과 운영에 쓰는 모델을 바꾸는 순서는 [`docs/reference/services/stt.md`](../docs/reference/services/stt.md)의 "모델을 바꾸는 법"에 있다.

## 표에 모델을 더할 때

1. 파일을 내려받아 sha256을 직접 셈한다.

   ```bash
   curl -fsSL "https://huggingface.co/ggerganov/whisper.cpp/resolve/<MODEL_REPO_REVISION>/ggml-<이름>.bin" | sha256sum
   ```

2. 그 저장소가 적어 둔 값과 같은지 본다(`lfs.oid`).

   ```bash
   curl -fsSL "https://huggingface.co/api/models/ggerganov/whisper.cpp/tree/<MODEL_REPO_REVISION>"
   ```

3. 둘이 같을 때만 표에 적는다. 저장소 커밋을 올리면 Dockerfile의 `MODEL_REPO_REVISION`도 함께 바꾸고 표의 값을 모두 다시 확인한다.
