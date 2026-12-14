.PHONY: build kind-build-and-load deploy-example reload-example delete-example

build:
	mkdir -p build
	go build -o build/sink ./cmd/server

kind-build-and-load:
	./scripts/kind-build-and-load.sh

deploy-example:
	kubectl apply -f examples/k8s/deployment.yaml

reload-example:
	kubectl rollout restart deployment gitea-cdevents-adapter

delete-example:
	kubectl delete -f examples/k8s/deployment.yaml
