
ifeq (,$(FRRK8S_VERSION))
IMG_TAG="main"
GOBIN=$(shell go env GOPATH)/bin
else
IMG_TAG=v${FRRK8S_VERSION}
endif

IMG_BASE ?= quay.io/metallb/frr-k8s
IMG ?= ${IMG_BASE}:${IMG_TAG}
NAMESPACE ?= "frr-k8s-system"
LOGLEVEL ?= "info"

# ENVTEST_K8S_VERSION refers to the version of kubebuilder assets to be downloaded by envtest binary.
ENVTEST_K8S_VERSION = 1.31.0

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

# Setting SHELL to bash allows bash commands to be executed by recipes.
# Options are set to exit when a recipe line exits non-zero or a piped command fails.
SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

.PHONY: all
all: build

##@ General

# The help target prints out all targets with their descriptions organized
# beneath their categories. The categories are represented by '##@' and the
# target descriptions by '##'. The awk commands is responsible for reading the
# entire set of makefiles included in this invocation, looking for lines of the
# file as xyz: ## something, and then pretty-format the target and help. Then,
# if there's a line with ##@ something, that gets pretty-printed as a category.
# More info on the usage of ANSI control characters for terminal formatting:
# https://en.wikipedia.org/wiki/ANSI_escape_code#SGR_parameters
# More info on the awk command:
# http://linuxcommand.org/lc3_adv_awk.php

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: manifests
manifests: controller-gen ## Generate WebhookConfiguration, ClusterRole and CustomResourceDefinition objects.
	$(CONTROLLER_GEN) rbac:roleName=daemon-role crd webhook paths="./..." output:crd:artifacts:config=config/crd/bases
	cp config/crd/bases/*.yaml charts/frr-k8s/charts/crds/templates

.PHONY: generate
generate: controller-gen ## Generate code containing DeepCopy, DeepCopyInto, and DeepCopyObject method implementations.
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."
	hack/update-codegen.sh

.PHONY: fmt
fmt: ## Run go fmt against code.
	go fmt ./...

.PHONY: vet
vet: ## Run go vet against code.
	go vet ./...

.PHONY: test
test: manifests generate fmt vet envtest ## Run tests.
	KUBEBUILDER_ASSETS="$(shell $(ENVTEST) use $(ENVTEST_K8S_VERSION) --bin-dir $(LOCALBIN) -p path)" \
	go test ./... -coverprofile cover.out

##@ Build

.PHONY: build
build: manifests generate fmt vet ## Build k8s-frr binary.
	go build -v -o bin/frr-k8s ./cmd/frr-k8s-controller
	go build -v -o bin/frr-metrics ./cmd/metrics
	go build -v -o bin/frr-status ./cmd/status
	go build -v -o bin/statuscleaner ./cmd/statuscleaner

.PHONY: run
run: manifests generate fmt vet ## Run a controller from your host.
	go run ./cmd/main.go

# If you wish built the k8s-frr image targeting other platforms you can use the --platform flag.
# (i.e. docker build --platform linux/arm64 ). However, you must enable docker buildKit for it.
# More info: https://docs.docker.com/develop/develop-images/build_enhancements/
COMMIT := $(shell git describe --dirty --always)
BRANCH = $(shell git rev-parse --abbrev-ref HEAD)

.PHONY: docker-build
docker-build: ## Build docker image with the k8s-frr.
	docker build -t ${IMG} --build-arg GIT_COMMIT=${COMMIT} --build-arg GIT_BRANCH=${BRANCH} .

.PHONY: docker-push
docker-push: ## Push docker image with the k8s-frr.
	docker push ${IMG}

CHART := charts/frr-k8s
# Output directory for the chart packaged by `make helm-chart`.
HELM_OUTPUT_DIR ?= build/helm
HELM_STAGE_DIR := build/helm-stage
# Controller image named by the chart: $(IMAGE_REGISTRY)/frr-k8s:$(IMAGE_TAG).
# IMAGE_REGISTRY=localhost names an image in the local Docker image store.
IMAGE_REGISTRY ?= localhost
ifeq ($(origin IMAGE_TAG),undefined)
IMAGE_TAG := $(shell git rev-parse --short=8 HEAD 2>/dev/null)
endif
HELM_REPO := $(patsubst %/,%,$(IMAGE_REGISTRY))/frr-k8s
HELM_IMG := $(HELM_REPO):$(IMAGE_TAG)
# Version of the packaged chart. The default is a pre-release of the chart's own
# version, so the archive is never named like a released chart; set it to package
# a release version.
HELM_CHART_VERSION ?= $(shell $(YQ) '.version' $(CHART)/Chart.yaml)-dev-$(IMAGE_TAG)
# FRR image used by the packaged chart, as repository:tag. Empty keeps the chart's own.
HELM_FRR_IMG ?=
# The tag is what follows a colon in the last path segment, so a registry port is not a tag.
HELM_FRR_TAG := $(if $(findstring :,$(notdir $(HELM_FRR_IMG))),$(lastword $(subst :, ,$(notdir $(HELM_FRR_IMG)))))
HELM_FRR_REPO := $(patsubst %:$(HELM_FRR_TAG),%,$(HELM_FRR_IMG))
# Both directories must be one non-empty path without spaces, and the output must be
# outside the staging directory, which is deleted after packaging.
HELM_CHECK_VARS = $(if $(filter-out 1,$(BUILD)),$(error BUILD must be 1 or unset))$(foreach v,HELM_OUTPUT_DIR HELM_STAGE_DIR,$(if $(filter 1,$(words $($(v)))),,$(error $(v) must be one path without spaces)))$(if $(filter $(abspath $(HELM_STAGE_DIR)) $(abspath $(HELM_STAGE_DIR))/%,$(abspath $(HELM_OUTPUT_DIR))),$(error HELM_OUTPUT_DIR must be outside $(HELM_STAGE_DIR)))$(if $(IMAGE_REGISTRY),,$(error IMAGE_REGISTRY must not be empty))$(if $(IMAGE_TAG),,$(error IMAGE_TAG must not be empty))$(if $(HELM_FRR_IMG),$(if $(HELM_FRR_TAG),,$(error HELM_FRR_IMG needs a tag, e.g. quay.io/frrouting/frr:10.6.2)))
# Platforms built with BUILD=1, e.g. linux/amd64,linux/arm64; empty builds for the
# host platform only. Loading more than one platform into the local image store
# needs Docker's containerd image store.
PLATFORMS ?=
HELM_BUILD_ARGS = -t $(HELM_IMG) \
	--build-arg GIT_COMMIT=$$(git describe --dirty --always) \
	--build-arg GIT_BRANCH=$$(git rev-parse --abbrev-ref HEAD)

.PHONY: helm-chart
# The chart in the source tree is not modified, and nothing is pushed.
helm-chart: helm yq ## Package the chart for $(IMAGE_REGISTRY)/frr-k8s:$(IMAGE_TAG); BUILD=1 builds that image first.
	$(HELM_CHECK_VARS)
	@printf '%s\n' '$(HELM_CHART_VERSION)' | grep -Eqx '[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?' \
		|| { echo "HELM_CHART_VERSION '$(HELM_CHART_VERSION)' is not a valid chart version, e.g. 1.0.2 or 1.0.2-dev-abc123"; exit 1; }
	@rm -f build/images
ifeq ($(BUILD),1)
ifeq ($(PLATFORMS),)
	docker build $(HELM_BUILD_ARGS) .
else
	@case '$(PLATFORMS)' in *,*) docker info -f '{{ .DriverStatus }}' | grep -q io.containerd.snapshotter \
		|| { echo "PLATFORMS=$(PLATFORMS) needs Docker's containerd image store to load a multi-platform image; enable it and retry"; exit 1; };; esac
	docker buildx build --platform $(PLATFORMS) --load $(HELM_BUILD_ARGS) .
endif
	@mkdir -p build && printf '%s\n' $(HELM_IMG) > build/images
endif
	@rm -rf $(HELM_STAGE_DIR) && rm -f $(HELM_OUTPUT_DIR)/$(notdir $(CHART))-[0-9]*.tgz && mkdir -p $(HELM_STAGE_DIR) $(HELM_OUTPUT_DIR)
	cp -R $(CHART) $(HELM_STAGE_DIR)/
	REPO='$(HELM_REPO)' TAG='$(IMAGE_TAG)' \
		$(YQ) -i '.frrk8s.image.repository = strenv(REPO) | .frrk8s.image.tag = strenv(TAG) | .frrk8s.image.tag style="double"' \
		$(HELM_STAGE_DIR)/$(notdir $(CHART))/values.yaml
	$(if $(HELM_FRR_IMG),FRR_REPO='$(HELM_FRR_REPO)' FRR_TAG='$(HELM_FRR_TAG)' \
		$(YQ) -i '.frrk8s.frr.image.repository = strenv(FRR_REPO) | .frrk8s.frr.image.tag = strenv(FRR_TAG) | .frrk8s.frr.image.tag style="double"' \
		$(HELM_STAGE_DIR)/$(notdir $(CHART))/values.yaml)
	VERSION='$(HELM_CHART_VERSION)' $(YQ) -i '.version = strenv(VERSION) | .version style="double"' $(HELM_STAGE_DIR)/$(notdir $(CHART))/Chart.yaml
	@out=$$($(HELM) template frr-k8s $(HELM_STAGE_DIR)/$(notdir $(CHART)) --namespace frr-k8s-system); \
		grep -q 'image: $(HELM_IMG)$$' <<<"$$out" $(if $(HELM_FRR_IMG),&& grep -q 'image: $(HELM_FRR_IMG)$$' <<<"$$out") \
		|| { echo "packaged chart does not use $(HELM_IMG)$(if $(HELM_FRR_IMG), and $(HELM_FRR_IMG))"; exit 1; }
	$(HELM) package $(HELM_STAGE_DIR)/$(notdir $(CHART)) -d $(HELM_OUTPUT_DIR)
	@rm -rf $(HELM_STAGE_DIR)
	@echo "Chart $(HELM_CHART_VERSION) uses image $(HELM_IMG)"

.PHONY: push-image
push-image: ## Push the image built by `make helm-chart BUILD=1` without rebuilding it
	@test -s build/images || { echo "no image to push; run make helm-chart BUILD=1 first"; exit 1; }
	xargs -t -n1 docker push < build/images

##@ Deployment

ifndef ignore-not-found
  ignore-not-found = false
endif


##@ Build Dependencies

## Location to install dependencies to
LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

## Tool Binaries
KIND ?= $(LOCALBIN)/kind
KUBECTL ?= $(LOCALBIN)/kubectl
KUSTOMIZE ?= $(LOCALBIN)/kustomize
CONTROLLER_GEN ?= $(LOCALBIN)/controller-gen
GINKGO ?= $(LOCALBIN)/ginkgo
GOLANGCI_LINT ?= $(LOCALBIN)/golangci-lint
ENVTEST ?= $(LOCALBIN)/setup-envtest
HELM ?= $(LOCALBIN)/helm
YQ ?= $(LOCALBIN)/yq
KUBECONFIG_PATH ?= $(LOCALBIN)/kubeconfig
APIDOCSGEN ?= $(LOCALBIN)/crd-ref-docs
export KUBECONFIG=$(KUBECONFIG_PATH)

## Tool Versions
KUSTOMIZE_VERSION ?= v5.0.0
CONTROLLER_TOOLS_VERSION ?= v0.17.3
KUBECTL_VERSION ?= v1.27.0
GINKGO_VERSION ?= v2.19.0
GOLANGCI_LINT_VERSION ?= v2.16.0
KIND_VERSION ?= v0.27.0
KIND_CLUSTER_NAME ?= frr-k8s
HELM_VERSION ?= v3.12.3
HELM_DOCS_VERSION ?= v1.10.0
YQ_VERSION ?= v4.54.3
APIDOCSGEN_VERSION ?= v0.3.0

.PHONY: install
install: kubectl manifests kustomize ## Install CRDs into the K8s cluster specified in $KUBECONFIG_PATH.
	$(KUSTOMIZE) build config/crd | $(KUBECTL) apply -f -

.PHONY: uninstall
uninstall: manifests kustomize ## Uninstall CRDs from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	$(KUSTOMIZE) build config/crd | $(KUBECTL) delete --ignore-not-found=$(ignore-not-found) -f -

.PHONY: deploy
deploy: deploy-cluster deploy-controller ## Deploy cluster and controller.

.PHONY: deploy-with-prometheus
deploy-with-prometheus: KUSTOMIZE_LAYER=prometheus
deploy-with-prometheus: deploy-cluster deploy-prometheus deploy-controller

.PHONY: deploy-prometheus
deploy-prometheus: kubectl
	$(KUBECTL) apply --server-side -f hack/prometheus/manifests/setup
	until $(KUBECTL) get servicemonitors --all-namespaces ; do date; sleep 1; echo ""; done
	$(KUBECTL) apply -f hack/prometheus/manifests/
	$(KUBECTL) -n monitoring wait --for=condition=Ready --all pods --timeout 300s

.PHONY: deploy-cluster
deploy-cluster: kubectl manifests kustomize kind load-on-kind ## Deploy a cluster for the controller.

KUSTOMIZE_LAYER ?= default
.PHONY: deploy-controller
deploy-controller: kubectl kustomize ## Deploy controller to the K8s cluster specified in $KUBECONFIG.
	cd config/frr-k8s && $(KUSTOMIZE) edit set image controller=${IMG}
	$(KUBECTL) -n ${NAMESPACE} delete ds frr-k8s-daemon || true
	$(KUBECTL) -n ${NAMESPACE} delete deployment frr-k8s-webhook-server || true

	$(KUSTOMIZE) build config/testenv/$(KUSTOMIZE_LAYER) | $(KUBECTL) apply -f -
	sleep 2s # wait for daemonset to be created
	$(KUBECTL) -n ${NAMESPACE} wait --for=condition=Ready --all pods --timeout 300s

.PHONY: deploy-helm
deploy-helm: helm deploy-cluster deploy-prometheus
	$(KUBECTL) create ns ${NAMESPACE} || true
	$(KUBECTL) label ns ${NAMESPACE} pod-security.kubernetes.io/enforce=privileged
	$(HELM) install frrk8s charts/frr-k8s/ --set frrk8s.image.tag=${IMG_TAG} --set frrk8s.logLevel=debug --set prometheus.rbacPrometheus=true \
	--set prometheus.serviceAccount=prometheus-k8s --set prometheus.namespace=monitoring --set prometheus.serviceMonitor.enabled=true \
	--set frrk8s.alwaysBlock='192.167.9.0/24\,fc00:f553:ccd:e799::/64' --set frrk8s.frrStatus.pollInterval='5s' --namespace ${NAMESPACE} $(HELM_ARGS)
	sleep 2s # wait for daemonset to be created
	$(KUBECTL) -n ${NAMESPACE} wait --for=condition=Ready --all pods --timeout 300s

.PHONY: undeploy
undeploy: ## Undeploy controller from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	$(KUSTOMIZE) build config/default | $(KUBECTL) delete --ignore-not-found=$(ignore-not-found) -f -

KUSTOMIZE_INSTALL_SCRIPT ?= "https://raw.githubusercontent.com/kubernetes-sigs/kustomize/master/hack/install_kustomize.sh"
.PHONY: kustomize
kustomize: $(KUSTOMIZE) ## Download kustomize locally if necessary. If wrong version is installed, it will be removed before downloading.
$(KUSTOMIZE): $(LOCALBIN)
	@if test -x $(LOCALBIN)/kustomize && ! $(LOCALBIN)/kustomize version | grep -q $(KUSTOMIZE_VERSION); then \
		echo "$(LOCALBIN)/kustomize version is not expected $(KUSTOMIZE_VERSION). Removing it before installing."; \
		rm -rf $(LOCALBIN)/kustomize; \
	fi
	GOBIN=$(LOCALBIN) go install sigs.k8s.io/kustomize/kustomize/v5@$(KUSTOMIZE_VERSION)

.PHONY: controller-gen
controller-gen: $(CONTROLLER_GEN) ## Download controller-gen locally if necessary. If wrong version is installed, it will be overwritten.
$(CONTROLLER_GEN): $(LOCALBIN)
	test -s $(LOCALBIN)/controller-gen && $(LOCALBIN)/controller-gen --version | grep -q $(CONTROLLER_TOOLS_VERSION) || \
	GOBIN=$(LOCALBIN) go install sigs.k8s.io/controller-tools/cmd/controller-gen@$(CONTROLLER_TOOLS_VERSION)

.PHONY: kubectl
kubectl: $(KUBECTL) ## Download kubectl locally if necessary. If wrong version is installed, it will be overwritten.
$(KUBECTL): $(LOCALBIN)
	test -s $(LOCALBIN)/kubectl && $(LOCALBIN)/kubectl version --client | grep -q $(KUBECTL_VERSION) || \
	curl -o $(LOCALBIN)/kubectl -LO https://dl.k8s.io/release/$(KUBECTL_VERSION)/bin/$$(go env GOOS)/$$(go env GOARCH)/kubectl
	chmod +x $(LOCALBIN)/kubectl

.PHONY: kind
kind: $(KIND) ## Download kind locally if necessary. If wrong version is installed, it will be overwritten.
$(KIND): $(LOCALBIN)
	test -s $(LOCALBIN)/kind && $(LOCALBIN)/kind --version | grep -q $(KIND_VERSION) || \
	GOBIN=$(LOCALBIN) go install sigs.k8s.io/kind@$(KIND_VERSION)

.PHONY: golangci-lint
golangci-lint: | $(LOCALBIN)
	test -s $(LOCALBIN)/golangci-lint && $(LOCALBIN)/golangci-lint version | grep -qF "version $(GOLANGCI_LINT_VERSION:v%=%) built with $$(go env GOVERSION) " || \
	GOBIN=$(LOCALBIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

.PHONY: helm
helm: $(HELM) ## Download helm locally if necessary. If wrong version is installed, it will be overwritten.
$(HELM): $(LOCALBIN)
	test -s $(LOCALBIN)/helm && $(LOCALBIN)/helm version | grep -q $(HELM_VERSION) || \
	USE_SUDO=false HELM_INSTALL_DIR=$(LOCALBIN) DESIRED_VERSION=$(HELM_VERSION) bash <(curl -s https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3)

.PHONY: yq
yq: $(YQ) ## Download yq locally if necessary. If wrong version is installed, it will be overwritten.
$(YQ): $(LOCALBIN)
	test -s $(LOCALBIN)/yq && $(LOCALBIN)/yq --version | grep -q $(YQ_VERSION) || \
	GOBIN=$(LOCALBIN) go install github.com/mikefarah/yq/v4@$(YQ_VERSION)

.PHONY: envtest
envtest: $(ENVTEST) ## Download envtest-setup locally if necessary.
$(ENVTEST): $(LOCALBIN)
	test -s $(LOCALBIN)/setup-envtest || GOBIN=$(LOCALBIN) go install sigs.k8s.io/controller-runtime/tools/setup-envtest@release-0.20

.PHONY: ginkgo
ginkgo: $(GINKGO) ## Download ginkgo locally if necessary. If wrong version is installed, it will be overwritten.
$(GINKGO): $(LOCALBIN)
	test -s $(LOCALBIN)/ginkgo && $(LOCALBIN)/ginkgo version | grep -q $(GINKGO_VERSION) || \
	GOBIN=$(LOCALBIN) go install github.com/onsi/ginkgo/v2/ginkgo@$(GINKGO_VERSION)

.PHONY:
crd-ref-docs: $(APIDOCSGEN) ## Download the api-doc-gen tool locally if necessary.
$(APIDOCSGEN): $(LOCALBIN)
	test -s $(LOCALBIN)/crd-ref-docs || \
	GOBIN=$(LOCALBIN) go install github.com/elastic/crd-ref-docs@$(APIDOCSGEN_VERSION)

.PHONY: e2etests
e2etests: ginkgo kubectl
	$(GINKGO) -v $(GINKGO_ARGS) --timeout=3h ./e2etests -- --kubectl=$(KUBECTL) $(TEST_ARGS)


.PHONY: kind-cluster
kind-cluster: kind
	KIND_BIN=$(LOCALBIN)/kind hack/kind.sh
	@echo 'kind cluster created, to use it please'
	@echo 'export KUBECONFIG=${KUBECONFIG_PATH}'

.PHONY: load-on-kind
load-on-kind: kind-cluster ## Load the docker image into the kind cluster.
	$(LOCALBIN)/kind load docker-image ${IMG} -n ${KIND_CLUSTER_NAME}

.PHONY: lint
lint: golangci-lint
	$(LOCALBIN)/golangci-lint run --timeout 10m0s ./...

.PHONY: bumplicense
bumplicense:
	hack/bumplicense.sh

.PHONY: checkuncommitted
checkuncommitted:
	git diff --exit-code

.PHONY: bumpall
bumpall: bumplicense manifests
	go mod tidy

KIND_EXPORT_LOGS ?=/tmp/kind_logs

.PHONY: kind-export-logs
kind-export-logs:
	$(LOCALBIN)/kind export logs --name ${KIND_CLUSTER_NAME} ${KIND_EXPORT_LOGS}

.PHONY: generate-all-in-one
generate-all-in-one: manifests kustomize ## Create manifests
	cd config/frr-k8s && $(KUSTOMIZE) edit set image controller=${IMG}
	cd config/frr-k8s && $(KUSTOMIZE) edit set namespace $(NAMESPACE)

	$(KUSTOMIZE) build config/default > config/all-in-one/frr-k8s.yaml
	$(KUSTOMIZE) build config/prometheus > config/all-in-one/frr-k8s-prometheus.yaml

.PHONY: helm-docs
helm-docs: ## Generate helm documentation
	docker run --rm -v $$(pwd):/app -w /app jnorwood/helm-docs:$(HELM_DOCS_VERSION) helm-docs

.PHONY: verify-helm-docs-comments
verify-helm-docs-comments: ## Check that all documented helm values have comments
	@if grep -n -E '\|\s*\|\s*$$' charts/frr-k8s/README.md; then \
	  echo "Error: Found helm values with empty descriptions in README.md"; \
	  echo "Please add documentation comments for all helm values int charts/frr-k8s/values.yaml"; \
	  exit 1; \
	fi

.PHONY: api-docs
api-docs: crd-ref-docs
	$(APIDOCSGEN) --config hack/crd-ref-docs.yaml --max-depth 10 --source-path "./api" --renderer=markdown --output-path ./API-DOCS.md

.PHONY: bumpversion
bumpversion:
	hack/release/pre_bump.sh
	hack/release/bumpversion.sh

.PHONY: cutrelease
cutrelease: bumpversion generate-all-in-one helm-docs
	hack/release/release.sh

.PHONY: demoenv
demoenv: deploy
	cd hack/demo && ./demo.sh
