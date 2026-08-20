# Evaluation build

SkillFlow is backend-only. The evaluation image preserves the complete Go toolchain and contains no Node, npm, package manifest, or frontend dependency.

```bash
./build_eval_docker.sh skillflow-eval linux/amd64
./build_eval_docker.sh skillflow-eval linux/arm64
```

Verify compilation and tests in each target-platform image:

```bash
docker run --rm --platform linux/amd64 skillflow-eval go build ./...
docker run --rm --platform linux/amd64 skillflow-eval go test -timeout=300s -count=1 ./...
docker run --rm --platform linux/arm64 skillflow-eval go build ./...
docker run --rm --platform linux/arm64 skillflow-eval go test -timeout=300s -count=1 ./...
```

`eval.Dockerfile` uses the official fixed `golang:1.26.1-bookworm` image, sets `GOTOOLCHAIN=local`, downloads modules before source copy, and runs `go build ./...` inside the image. The script accepts an image name and optional platform; the default platform is `linux/amd64`.

