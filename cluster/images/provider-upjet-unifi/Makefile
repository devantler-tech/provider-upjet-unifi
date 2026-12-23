# ====================================================================================
# Setup Project

include ../../../build/makelib/common.mk

# ====================================================================================
#  Options

include ../../../build/makelib/imagelight.mk

# ====================================================================================
# Targets

img.build:
	@$(INFO) docker build $(IMAGE)
	@$(MAKE) BUILD_ARGS="--load" img.build.shared
	@$(OK) docker build $(IMAGE)

img.publish:
	@$(INFO) Skipping image publish for $(IMAGE)
	@echo Publish is deferred to xpkg machinery
	@$(OK) Image publish skipped for $(IMAGE)

img.build.shared:
	@cp Dockerfile $(IMAGE_TEMP_DIR) || $(FAIL)
	@cp terraformrc.hcl $(IMAGE_TEMP_DIR) || $(FAIL)
	@cp bundled-notices.sh $(IMAGE_TEMP_DIR) || $(FAIL)
	@cp -r $(OUTPUT_DIR)/bin/ $(IMAGE_TEMP_DIR)/bin || $(FAIL)
	@# Collect the notices of every module in the provider. The tool runs on this machine, so it is built for it.
	@env -u GOOS -u GOARCH GOBIN=$(IMAGE_TEMP_DIR)/tools go install github.com/google/go-licenses/v2@v2.0.1 || $(FAIL)
	@cd $(ROOT_DIR) && GOROOT="$$(go env GOROOT)" GOOS=linux CGO_ENABLED=0 $(IMAGE_TEMP_DIR)/tools/go-licenses save ./cmd/provider \
		--ignore github.com/devantler-tech --save_path $(IMAGE_TEMP_DIR)/licenses || $(FAIL)
	@# The tool also copies the full source of MPL-2.0 modules (40 MB). Name their exact versions instead.
	@find $(IMAGE_TEMP_DIR)/licenses -type f ! -iname "LICENSE*" ! -iname "LICENCE*" ! -iname "NOTICE*" ! -iname "COPY*" -delete || $(FAIL)
	@cd $(ROOT_DIR) && go list -deps -f "{{with .Module}}{{if .Version}}https://pkg.go.dev/{{.Path}}@{{.Version}}{{end}}{{end}}" \
		./cmd/provider | sort -u > $(IMAGE_TEMP_DIR)/licenses/SOURCES || $(FAIL)
	@cp $(ROOT_DIR)/LICENSE $(IMAGE_TEMP_DIR)/licenses/LICENSE || $(FAIL)
	@goroot="$$(go env GOROOT)"; cp "$$goroot/LICENSE" $(IMAGE_TEMP_DIR)/licenses/GO-LICENSE 2>/dev/null || \
		cp "$$goroot/../LICENSE" $(IMAGE_TEMP_DIR)/licenses/GO-LICENSE || $(FAIL)
	@# Fail the build when a module in the provider has no notice.
	@for binary in $(IMAGE_TEMP_DIR)/bin/linux_*/provider; do \
		modules="$$(go version -m "$$binary" | awk '$$1 == "dep" && $$2 !~ /^github.com\/devantler-tech\// {print $$2}')"; \
		[ -n "$$modules" ] || { echo "cannot read the modules in $$binary"; exit 1; }; \
		for module in $$modules; do \
			[ -n "$$(find "$(IMAGE_TEMP_DIR)/licenses/$$module" -type f 2>/dev/null)" ] || \
				{ echo "no license notice for $$module"; exit 1; }; \
		done; \
	done || $(FAIL)
	@docker buildx build $(BUILD_ARGS) \
		--platform $(IMAGE_PLATFORMS) \
		--build-arg TERRAFORM_VERSION=$(TERRAFORM_VERSION) \
		--build-arg TERRAFORM_PROVIDER_SOURCE=$(TERRAFORM_PROVIDER_SOURCE) \
		--build-arg TERRAFORM_PROVIDER_VERSION=$(TERRAFORM_PROVIDER_VERSION) \
		--build-arg TERRAFORM_PROVIDER_REPO_PATH=$(patsubst https://github.com/%,%,$(TERRAFORM_PROVIDER_REPO)) \
		--build-arg TERRAFORM_PROVIDER_DOWNLOAD_NAME=$(TERRAFORM_PROVIDER_DOWNLOAD_NAME) \
		--build-arg TERRAFORM_PROVIDER_DOWNLOAD_URL_PREFIX=$(TERRAFORM_PROVIDER_DOWNLOAD_URL_PREFIX) \
		--build-arg TERRAFORM_NATIVE_PROVIDER_BINARY=$(TERRAFORM_NATIVE_PROVIDER_BINARY) \
		--build-arg TERRAFORM_SHA256_LINUX_AMD64=$(TERRAFORM_SHA256_LINUX_AMD64) \
		--build-arg TERRAFORM_SHA256_LINUX_ARM64=$(TERRAFORM_SHA256_LINUX_ARM64) \
		--build-arg TERRAFORM_PROVIDER_SHA256_LINUX_AMD64=$(TERRAFORM_PROVIDER_SHA256_LINUX_AMD64) \
		--build-arg TERRAFORM_PROVIDER_SHA256_LINUX_ARM64=$(TERRAFORM_PROVIDER_SHA256_LINUX_ARM64) \
		-t $(IMAGE) \
		$(IMAGE_TEMP_DIR) || $(FAIL)

img.promote:
	@$(INFO) Skipping image promotion from $(FROM_IMAGE) to $(TO_IMAGE)
	@echo Promote is deferred to xpkg machinery
	@$(OK) Image promotion skipped for $(FROM_IMAGE) to $(TO_IMAGE)
