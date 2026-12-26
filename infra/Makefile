# Deployment commands shared by the root and infra Makefiles.
INFRA_MAKEFILE := $(lastword $(MAKEFILE_LIST))
REPO_ROOT := $(abspath $(dir $(INFRA_MAKEFILE))/..)
PYTHON ?= python3
NODE ?= node
DOCKER ?= docker
COMPOSE_ENV ?= prod
ENV_FILE ?=
REMOTE_ENV_FILE ?=
SERVICE ?=
COMPOSE = ENV_FILE="$(ENV_FILE)" REMOTE_ENV_FILE="$(REMOTE_ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" "$(COMPOSE_ENV)"
BACKEND_VERSION ?= $(shell cat "$(REPO_ROOT)/backend/VERSION")
FRONTEND_VERSION ?= $(shell $(NODE) -p "require('$(REPO_ROOT)/frontend/apps/shell/package.json').version")
BUILD_PLATFORM ?= linux/arm64
ifndef INFRA_EMBEDDED
.DEFAULT_GOAL := infra-help
endif

.PHONY: module-check scheduler-env scheduler-env-check workflow-check migrations-check cd-runtime-check cd-check cd-preflight cd-status cd-verify cd-rollback infra-help compose-config compose-up compose-down compose-logs compose-ps compose-pull compose-restart \
 compose-dev-up compose-prod-up compose-gateway-up compose-remote-up compose-external-up \
 dev-https-setup dev-https-up dev-https-secrets dev-https-trust \
 infra-check infra-runtime-check infra-nginx-check infra-test docker-build docker-run backend-dev backend-dev-logs \
 sso-up sso-down sso-status sso-reconcile-keycloak dev-seed-users dev-seed-users-remove
infra-help:
	@echo 'Deployment commands (COMPOSE_ENV defaults to prod):'
	@echo '  make compose-config                        Validate configuration; starts nothing'
	@echo '  make compose-up                            Start/reconcile in background [SERVICE=backend]'
	@echo '  make compose-down                          Stop/remove selected stack; keep data volumes'
	@echo '  make compose-logs                          Follow logs [SERVICE=backend]'
	@echo '  make compose-ps                            Show selected stack status'
	@echo '  make compose-pull                          Download images [SERVICE=backend]'
	@echo '  make compose-restart                       Restart existing containers [SERVICE=backend]'
	@echo '  Modes: COMPOSE_ENV=prod, dev, gateway, remote, or external (choose one)'
	@echo ''
	@echo 'Start shortcuts (each fixes its own mode; all accept SERVICE):'
	@echo '  make compose-dev-up                        Build and start local development'
	@echo '  make compose-prod-up                       Start production image tags'
	@echo '  make compose-gateway-up                    Start production with container Nginx'
	@echo '  make compose-remote-up                     Start production for remote Nginx'
	@echo '  make compose-external-up                   Build/start development with external Keycloak'
	@echo ''
	@echo 'Local HTTPS dev stack (Keycloak issuer https://localhost:8443; infra/compose/local-https/README.md):'
	@echo '  make dev-https-setup                       Create the local CA, certificates and trust bundle'
	@echo '  make dev-https-trust                       Trust the local CA in the macOS keychain (sudo)'
	@echo '  make dev-https-up                          Build and start the dev stack with HTTPS Keycloak'
	@echo '  make dev-https-secrets                     Save the clims/poesgo client secrets from dev Keycloak'
	@echo '  LOCAL_HTTPS=1 make <dev command>           Keep HTTPS for dev, backend-dev, compose-* COMPOSE_ENV=dev'
	@echo ''
	@echo 'Checks:'
	@echo '  make infra-check                           Validate CD and Compose/env/path/launcher contracts'
	@echo '  make infra-runtime-check                   Test container startup with disposable fixtures'
	@echo '  make infra-nginx-check                     Test gateway, host and remote-IP routing'
	@echo '  make infra-test                            Run all three infrastructure checks'
	@echo '  make workflow-check                        Lint active Actions workflows and deployment shell scripts'
	@echo '  make migrations-check                      Test fresh and previous-schema PostgreSQL migrations'
	@echo '  make cd-runtime-check                      Test rollout/rollback with isolated container fixtures'
	@echo '  make distro-show                            List distribution.json module versions'
	@echo '  make distro-sync [DRY_RUN=1]                Apply distribution.json to go.mod, npm pins and locks'
	@echo '  make distro-check                           Fail if pins differ from distribution.json'
	@echo '  make portal-config-check [PORTAL_CONFIG=f]  Validate portal-config.json (branding, modules, extensions)'
	@echo '  make module-check URL=entry PORTAL=url [MOUNT=1] [MODULE_CONFIG=json]'
	@echo '                                              Check a hosted microfrontend loads in that portal'
	@echo '  make scheduler-env COMPOSE_ENV=external     Generate private portal/Health BI scheduler settings'
	@echo '  make scheduler-env-check                    Test env generation and credential preservation'
	@echo ''
	@echo 'ENV_FILE overrides the main env file; REMOTE_ENV_FILE selects the remote overlay.'
	@echo 'Defaults: infra/env/prod.env (prod, remote, gateway, distribution) and infra/env/dev.env (dev, external); dev has an example fallback.'
	@echo 'Override paths are relative to the repo root or absolute. Env files are never sourced.'
	@echo 'Guide: docs/make.md (prerequisites, examples, generated files and command effects).'
	@echo 'CD: make cd-check; server commands cd-preflight, cd-status, cd-verify, cd-rollback [DEPLOY_CONFIG=...]'
	@echo ''
	@echo 'Identity-sync e2e (disposable, synthetic data; see infra/compose/identity-sync-e2e/README.md):'
	@echo '  make identity-sync-e2e-up                  Build, start and seed the stack; prove health [CLIMS_REPO= POES_REPO=]'
	@echo '  make identity-sync-e2e-test                Fresh stack, all e2e suites, migrations-check, then down -v'
	@echo '  make identity-sync-e2e-down                Stop it and delete its volumes (docker compose down -v)'

compose-config:
	$(COMPOSE) config --quiet
compose-up:
	$(COMPOSE) up -d $(SERVICE)
compose-down:
	$(COMPOSE) down
compose-logs:
	$(COMPOSE) logs -f $(SERVICE)
compose-ps:
	$(COMPOSE) ps
compose-pull:
	$(COMPOSE) pull $(SERVICE)
compose-restart:
	$(COMPOSE) restart $(SERVICE)
compose-dev-up:
	ENV_FILE="$(ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" dev up --build -d $(SERVICE)
compose-prod-up:
	ENV_FILE="$(ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" prod up -d $(SERVICE)
compose-gateway-up:
	ENV_FILE="$(ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" gateway up -d $(SERVICE)
compose-remote-up:
	ENV_FILE="$(ENV_FILE)" REMOTE_ENV_FILE="$(REMOTE_ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" remote up -d $(SERVICE)
compose-external-up:
	ENV_FILE="$(ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" external up --build -d $(SERVICE)
# Local HTTPS dev stack (infra/compose/local-https/README.md). LOCAL_HTTPS=1 on
# any dev-mode command (make dev, backend-dev, compose-* COMPOSE_ENV=dev) keeps
# the HTTPS override applied; export it in your shell to make it stick.
LOCAL_HTTPS_CA = $${LOCAL_HTTPS_DIR:-$$HOME/.moh-dev-https}/ca.crt
dev-https-setup:
	sh "$(REPO_ROOT)/infra/compose/local-https/setup.sh"
dev-https-up:
	LOCAL_HTTPS=1 ENV_FILE="$(ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" dev up --build -d $(SERVICE)
dev-https-secrets:
	sh "$(REPO_ROOT)/infra/compose/local-https/setup.sh" --secret
dev-https-trust:
	@test -f "$(LOCAL_HTTPS_CA)" || { echo "Run 'make dev-https-setup' first." >&2; exit 2; }
	@if [ "$$(uname)" = Darwin ]; then \
	  echo "Trusting $(LOCAL_HTTPS_CA) in the macOS System keychain (asks for your password)"; \
	  sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain "$(LOCAL_HTTPS_CA)"; \
	else \
	  echo "Import $(LOCAL_HTTPS_CA) into your browser or system trust store."; \
	fi
backend-dev:
	ENV_FILE="$(ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" dev up --build backend
backend-dev-logs:
	ENV_FILE="$(ENV_FILE)" sh "$(REPO_ROOT)/infra/scripts/compose.sh" dev logs -f backend
infra-check: cd-check scheduler-env-check
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-compose.py"
infra-runtime-check:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-compose-runtime.py"
infra-nginx-check:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-nginx.py"
infra-test: infra-check infra-runtime-check infra-nginx-check

workflow-check:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/check-workflows.py"
migrations-check:
	GO_CMD="$(if $(GO_CMD),$(GO_CMD),go)" $(PYTHON) "$(REPO_ROOT)/infra/scripts/test-migrations.py"
cd-runtime-check:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-cd-runtime.py"

# The distribution: distribution.json lists every backend and frontend module
# version; distro-sync writes go.mod, module-sources.json and the locks from it.
distro-show:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/distribution.py" show
distro-check:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/distribution.py" check
distro-sync:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/distribution.py" sync $(if $(DRY_RUN),--dry-run,)
distro-test:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-distribution.py"
# portal-config.json: one deployment's branding, modules and extensions.
PORTAL_CONFIG ?=
portal-config-check:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/portal_config.py" check $(PORTAL_CONFIG)
portal-config-test:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-portal-config.py"

# A separately hosted microfrontend (application manifest entryUrl): checks CORS,
# shared imports against PORTAL's import map, and the lifecycle exports in
# Chromium. MOUNT=1 also mounts and unmounts it; MODULE_CONFIG passes launch.config.
# Needs the frontend dependencies and Playwright's Chromium (npx playwright install chromium).
URL ?=
PORTAL ?=
MOUNT ?=
MODULE_CONFIG ?=
module-check:
	@test -n "$(URL)" -a -n "$(PORTAL)" || { echo 'Usage: make module-check URL=https://host/single-spa.js PORTAL=https://portal.example.org [MOUNT=1] [MODULE_CONFIG='"'"'{"apiBaseUrl":"..."}'"'"']'; exit 2; }
	cd "$(REPO_ROOT)/frontend" && node scripts/module-check.mjs "$(URL)" --portal "$(PORTAL)" $(if $(MOUNT),--mount,) $(if $(MODULE_CONFIG),--config '$(MODULE_CONFIG)',)

HEALTHBI_ENV_FILE ?=
HEALTH_BI_URL ?=
HEALTH_BI_PUBLIC_URL ?=
SCHEDULER_CLIENT_SECRET_FILE ?=
scheduler-env:
	SCHEDULER_MODE="$(COMPOSE_ENV)" SCHEDULER_ENV_FILE="$(ENV_FILE)" \
	 HEALTHBI_ENV_FILE="$(HEALTHBI_ENV_FILE)" HEALTH_BI_URL="$(HEALTH_BI_URL)" \
	 HEALTH_BI_PUBLIC_URL="$(HEALTH_BI_PUBLIC_URL)" SCHEDULER_CLIENT_SECRET_FILE="$(SCHEDULER_CLIENT_SECRET_FILE)" \
	 $(PYTHON) "$(REPO_ROOT)/infra/scripts/scheduler-env.py"
scheduler-env-check:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-scheduler-env.py"

DEPLOY_CONFIG ?= /etc/moh-sso/deploy.json
DEPLOY_RELEASE ?=
cd-check:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-cd.py"
cd-preflight:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/cd_server.py" preflight --config "$(DEPLOY_CONFIG)" $(if $(DEPLOY_RELEASE),--release "$(DEPLOY_RELEASE)",)
cd-status:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/cd_server.py" status --config "$(DEPLOY_CONFIG)"
cd-verify:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/cd_server.py" verify --config "$(DEPLOY_CONFIG)"
cd-rollback:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/cd_server.py" rollback --config "$(DEPLOY_CONFIG)"

docker-build:
	$(DOCKER) build -f "$(REPO_ROOT)/infra/docker/backend/Dockerfile" --build-arg VERSION="$(BACKEND_VERSION)" -t moh-sso-dashboard-backend:local "$(REPO_ROOT)"
	$(DOCKER) build -f "$(REPO_ROOT)/infra/docker/frontend/Dockerfile" --build-arg VERSION="$(FRONTEND_VERSION)" -t moh-sso-dashboard-frontend:local "$(REPO_ROOT)"
docker-run: compose-up

sso-up:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/local-sso.py" up
sso-down:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/local-sso.py" down
sso-status:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/local-sso.py" status
sso-reconcile-keycloak:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/local-sso.py" reconcile-keycloak
# Sample users for the dev stack, so every Users column has data
# (infra/scripts/seed-dev-users.py). Only seed.* accounts are touched.
dev-seed-users:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/seed-dev-users.py"
dev-seed-users-remove:
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/seed-dev-users.py" --remove

# -----------------------------
# Kubernetes Local (Docker Desktop)
# -----------------------------

K8S_NAMESPACE = sso-local
HELM_RELEASE = moh-sso-dashboard
HELM_CHART = $(REPO_ROOT)/infra/helm/moh-sso
VALUES_LOCAL = $(REPO_ROOT)/infra/helm/moh-sso/values-local.yaml
VALUES_DEV = $(REPO_ROOT)/infra/helm/moh-sso/values-dev.yaml
VALUES_PROD = $(REPO_ROOT)/infra/helm/moh-sso/values-prod.yaml

BACKEND_IMAGE = moh-sso-dashboard-backend:local
FRONTEND_IMAGE = moh-sso-dashboard-frontend:local

.PHONY: local-namespace
local-namespace:
	@echo "📦 Ensuring namespace exists..."
	kubectl get namespace $(K8S_NAMESPACE) >/dev/null 2>&1 || kubectl create namespace $(K8S_NAMESPACE)

.PHONY: local-build
local-build:
	@echo "🐳 Building backend (Dockerfile.dev) for arm64..."
	docker buildx build \
		--platform $(BUILD_PLATFORM) \
		-f $(REPO_ROOT)/infra/docker/backend/Dockerfile.dev \
		-t $(BACKEND_IMAGE) \
		--load \
		$(REPO_ROOT)
	@echo "🐳 Building frontend (Dockerfile.dev) for arm64..."
	docker buildx build \
		--platform $(BUILD_PLATFORM) \
		-f $(REPO_ROOT)/infra/docker/frontend/Dockerfile.dev \
		-t $(FRONTEND_IMAGE) \
		--load \
		$(REPO_ROOT)
	@echo "✅ Local arm64 images built and loaded into containerd"


.PHONY: local-up
local-up: local-namespace
	@echo "🚀 Deploying to Kubernetes (local)..."
	helm upgrade --install $(HELM_RELEASE) $(HELM_CHART) \
		-n $(K8S_NAMESPACE) \
		-f $(VALUES_LOCAL)
	@echo "✅ Deployment applied"

.PHONY: local-down
local-down:
	@echo "🧯 Uninstalling local release..."
	helm uninstall $(HELM_RELEASE) -n $(K8S_NAMESPACE) || true

.PHONY: local-restart
local-restart:
	@echo "🔄 Restarting backend & frontend..."
	kubectl rollout restart deployment $(HELM_RELEASE)-backend -n $(K8S_NAMESPACE)
	kubectl rollout restart deployment $(HELM_RELEASE)-frontend -n $(K8S_NAMESPACE)

.PHONY: local-logs
local-logs:
	kubectl get pods -n $(K8S_NAMESPACE)

.PHONY: local-backend-logs
local-backend-logs:
	kubectl logs -f deployment/$(HELM_RELEASE)-backend -n $(K8S_NAMESPACE)

.PHONY: local-keycloak-logs
local-keycloak-logs:
	kubectl logs -f statefulset/$(HELM_RELEASE)-keycloak -n $(K8S_NAMESPACE)

.PHONY: local-forward
local-forward:
	@echo "🌐 Port forwarding..."
	@echo "Frontend:  http://localhost:3000"
	@echo "Backend:   http://localhost:9000"
	@echo "Keycloak:  http://localhost:8081"
	kubectl port-forward svc/$(HELM_RELEASE)-frontend 3000:80 -n $(K8S_NAMESPACE) & \
	kubectl port-forward svc/$(HELM_RELEASE)-backend 9000:9000 -n $(K8S_NAMESPACE) & \
	kubectl port-forward svc/$(HELM_RELEASE)-keycloak 8081:8080 -n $(K8S_NAMESPACE)

.PHONY: local
local: local-build local-up
	@echo "🎉 Local stack deployed!"
	@echo "Run 'make local-forward' to access services."

.PHONY: helm-lint
helm-lint:
	@echo "🔎 Linting Helm chart..."
	helm lint $(HELM_CHART)

.PHONY: helm-template-local
helm-template-local:
	@echo "🧾 Rendering local Helm values..."
	helm template $(HELM_RELEASE) $(HELM_CHART) -f $(VALUES_LOCAL)

.PHONY: helm-template-dev
helm-template-dev:
	@echo "🧾 Rendering dev Helm values..."
	helm template $(HELM_RELEASE) $(HELM_CHART) -f $(VALUES_DEV)

.PHONY: helm-template-prod
helm-template-prod:
	@test -n "$(BACKEND_TAG)" || (echo "BACKEND_TAG is required for helm-template-prod" && exit 1)
	@test -n "$(FRONTEND_TAG)" || (echo "FRONTEND_TAG is required for helm-template-prod" && exit 1)
	@echo "🧾 Rendering prod Helm values..."
	helm template $(HELM_RELEASE) $(HELM_CHART) -f $(VALUES_PROD) \
		--set backend.image.tag=$(BACKEND_TAG) \
		--set frontend.image.tag=$(FRONTEND_TAG)

.PHONY: helm-check
helm-check: helm-lint helm-template-local helm-template-dev
	@echo "✅ Helm chart checks passed"

.PHONY: helm-check-prod
helm-check-prod: helm-lint helm-template-prod
	@echo "✅ Helm production chart checks passed"

# -----------------------------
# Kubernetes DEV (Cluster)
# -----------------------------

DEV_NAMESPACE = sso-dev
.PHONY: dev-up
dev-up:
	@echo "🚀 Deploying DEV environment..."
	helm upgrade --install $(HELM_RELEASE) $(HELM_CHART) \
		-n $(DEV_NAMESPACE) \
		-f $(VALUES_DEV)

.PHONY: dev-down
dev-down:
	@echo "🧯 Removing DEV release..."
	helm uninstall $(HELM_RELEASE) -n $(DEV_NAMESPACE) || true

.PHONY: dev-restart
dev-restart:
	@echo "🔄 Restarting backend & frontend..."
	kubectl rollout restart deployment $(HELM_RELEASE)-backend -n $(DEV_NAMESPACE)
	kubectl rollout restart deployment $(HELM_RELEASE)-frontend -n $(DEV_NAMESPACE)

.PHONY: dev-logs
dev-logs:
	kubectl get pods -n $(DEV_NAMESPACE)

.PHONY: dev-logs-watch
dev-logs-watch:
	kubectl get pods -n $(DEV_NAMESPACE) -w

.PHONY: dev-backend-logs
dev-backend-logs:
	kubectl logs -f deployment/$(HELM_RELEASE)-backend -n $(DEV_NAMESPACE)

.PHONY: dev-frontend-logs
dev-frontend-logs:
	kubectl logs -f deployment/$(HELM_RELEASE)-frontend -n $(DEV_NAMESPACE)

# -----------------------------
# Kubernetes PROD
# -----------------------------

PROD_NAMESPACE = sso-prod
.PHONY: prod-up
prod-up:
	@echo "🚀 Deploying PROD environment..."
	@test -n "$(BACKEND_TAG)" || (echo "BACKEND_TAG is required for prod-up" && exit 1)
	@test -n "$(FRONTEND_TAG)" || (echo "FRONTEND_TAG is required for prod-up" && exit 1)
	helm upgrade --install $(HELM_RELEASE) $(HELM_CHART) \
		-n $(PROD_NAMESPACE) \
		-f $(VALUES_PROD) \
		--set backend.image.tag=$(BACKEND_TAG) \
		--set frontend.image.tag=$(FRONTEND_TAG)

.PHONY: prod-down
prod-down:
	@echo "🧯 Removing PROD release..."
	helm uninstall $(HELM_RELEASE) -n $(PROD_NAMESPACE) || true


.PHONY: prod-restart
prod-restart:
	@echo "🔄 Restarting backend & frontend..."
	kubectl rollout restart deployment $(HELM_RELEASE)-backend -n $(PROD_NAMESPACE)
	kubectl rollout restart deployment $(HELM_RELEASE)-frontend -n $(PROD_NAMESPACE)

.PHONY: prod-logs
prod-logs:
	kubectl get pods -n $(PROD_NAMESPACE)

.PHONY: prod-backend-logs
prod-backend-logs:
	kubectl logs -f deployment/$(HELM_RELEASE)-backend -n $(PROD_NAMESPACE)

.PHONY: prod-frontend-logs
prod-frontend-logs:
	kubectl logs -f deployment/$(HELM_RELEASE)-frontend -n $(PROD_NAMESPACE)

# ---------------------------------------------------------------------------
# Identity-sync end-to-end stack (docs/architecture/identity-sync.md, Phase 2).
# Compose project "idsync-e2e"; host ports 18443 (Caddy) only.
# ---------------------------------------------------------------------------
IDSYNC_E2E_DIR := $(REPO_ROOT)/infra/compose/identity-sync-e2e
CLIMS_REPO ?= $(abspath $(REPO_ROOT)/../clims)
POES_REPO ?= $(abspath $(REPO_ROOT)/../poesGo)
IDSYNC_E2E_COMPOSE = CLIMS_REPO="$(CLIMS_REPO)" POES_REPO="$(POES_REPO)" $(DOCKER) compose -p idsync-e2e -f "$(IDSYNC_E2E_DIR)/compose.yaml"

.PHONY: identity-sync-e2e-up identity-sync-e2e-down identity-sync-e2e-test identity-sync-e2e-smoke
identity-sync-e2e-up:
	@test -d "$(CLIMS_REPO)/backend" || { echo "CLIMS_REPO=$(CLIMS_REPO) is not a CLIMS checkout"; exit 1; }
	@test -d "$(POES_REPO)/backend" || { echo "POES_REPO=$(POES_REPO) is not a poesGo checkout"; exit 1; }
	"$(IDSYNC_E2E_DIR)/scripts/build-portal.sh"
	# No --wait: it races with the one-shot jobs (a job that exits during the wait
	# fails it). registry-seed starts last, after every long-running service is
	# healthy, and "wait" returns its exit code.
	$(IDSYNC_E2E_COMPOSE) up -d --build
	$(IDSYNC_E2E_COMPOSE) wait registry-seed
	CLIMS_REPO="$(CLIMS_REPO)" POES_REPO="$(POES_REPO)" "$(IDSYNC_E2E_DIR)/scripts/smoke.sh"

identity-sync-e2e-smoke:
	CLIMS_REPO="$(CLIMS_REPO)" POES_REPO="$(POES_REPO)" "$(IDSYNC_E2E_DIR)/scripts/smoke.sh"

# Every suite against a freshly started stack (down -v, up), then migrations-check,
# then down -v. Exits non-zero when any suite fails. IDSYNC_E2E_KEEP=1 leaves the
# stack up afterwards. See e2e/identity-sync/README.md.
identity-sync-e2e-test:
	CLIMS_REPO="$(CLIMS_REPO)" POES_REPO="$(POES_REPO)" "$(REPO_ROOT)/e2e/identity-sync/run-all.sh"

identity-sync-e2e-down:
	$(IDSYNC_E2E_COMPOSE) --profile tools down -v --remove-orphans

# backend/core release checks (never tag or push). VERSION=v0.1.0
core-release-check:
	@test -n "$(VERSION)" || (echo "VERSION is required, e.g. VERSION=v0.1.0" && exit 2)
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-core-release.py" --version "$(VERSION)" --source local

core-release-verify:
	@test -n "$(VERSION)" || (echo "VERSION is required, e.g. VERSION=v0.1.0" && exit 2)
	$(PYTHON) "$(REPO_ROOT)/infra/scripts/test-core-release.py" --version "$(VERSION)" --source proxy

.PHONY: core-release-check core-release-verify
