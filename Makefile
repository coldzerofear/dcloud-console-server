
# Image URL to use all building/pushing image targets
IMG_REPOSITORY ?= registry.tydic.com/dcloud/dcloud-console-server
IMG_TAG ?= latest
IMG ?= ${IMG_REPOSITORY}:${IMG_TAG}
GOLANG_VERSION ?= 1.22.3

SRC_PATHS_TESTS = ./pkg/...
PROJECT_NAME = dcloud-console-server
MANIFETS_PATH = ./manifests

LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

KUSTOMIZE ?= $(LOCALBIN)/kustomize
KUSTOMIZE_VERSION ?= v4.5.7
KUSTOMIZE_INSTALL_SCRIPT ?= "https://raw.githubusercontent.com/kubernetes-sigs/kustomize/master/hack/install_kustomize.sh"

KUBECONFIG ?= ~/.kube/config

.PHONY:build
build: fmt vet
	go build -o bin/apiserver cmd/api-server/main.go
	go build -o bin/webserver cmd/web-server/main.go

.PHONY: build-container
build-container: fmt vet test
	docker manifest rm ${IMG} || true && \
    docker build --build-arg TARGET_ARCH=amd64 --build-arg GOLANG_VERSION=$(GOLANG_VERSION) --manifest=${IMG} . && \
    docker build --build-arg TARGET_ARCH=s390x --build-arg GOLANG_VERSION=$(GOLANG_VERSION) --manifest=${IMG} . && \
    docker build --build-arg TARGET_ARCH=arm64 --build-arg GOLANG_VERSION=$(GOLANG_VERSION) --manifest=${IMG} .

.PHONY: push-container
push-container:
	docker manifest push ${IMG}

.PHONY: manifests
manifests:
	cd manifests && IMG_REPOSITORY=${IMG_REPOSITORY} IMG_TAG=${IMG_TAG} envsubst < kustomization.yaml.in > kustomization.yaml

.PHONY: kustomize
kustomize: $(KUSTOMIZE) ## Download kustomize locally if necessary.
$(KUSTOMIZE): $(LOCALBIN)
	test -s $(LOCALBIN)/kustomize || curl -s $(KUSTOMIZE_INSTALL_SCRIPT) | bash -s -- $(subst v,,$(KUSTOMIZE_VERSION)) $(LOCALBIN)

.PHONY: release-manifests
release-manifests: kustomize manifests
	mkdir -p ./deploy
	$(KUSTOMIZE) build ${MANIFETS_PATH} > ./deploy/${PROJECT_NAME}.yaml

.PHONY: deploy
deploy: manifests
	kubectl apply -k manifests

.PHONY: undeploy
undeploy: manifests
	kubectl delete -k manifests

.PHONY: test
test:
	go test -v $(SRC_PATHS_TESTS)

.PHONY: functest
functest:
	KUBECONFIG=$(KUBECONFIG) go test -v -timeout 0 -count 1 ./tests/...

.PHONY: fmt
fmt:
	go fmt ./...

.PHONY: vet
vet:
	go vet ./...
