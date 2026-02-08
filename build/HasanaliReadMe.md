docker build .. -f Dockerfile --build-arg COMMIT="$(git rev-parse --short HEAD)" --build-arg VERSION="3.35.0.2-custom" -t hasanalinejati/nakama:3.35.0.2-custom

