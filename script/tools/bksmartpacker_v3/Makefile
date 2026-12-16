# bksmartpacker_v3 构建入口（兼容旧 Makefile 用法）。
# go build 只在 justfile 中定义，这里仅做转发，避免两套参数漂移。

SHELL := /bin/sh
JUST  ?= just

.PHONY: build build-cli build-cli-arm64 help

build:  ## 编译当前平台到 script/bin/
	@cd $(CURDIR) && $(JUST) build

build-cli:  ## 编译 linux/darwin/windows amd64
	@cd $(CURDIR) && PLATFORM=linux-amd64   $(JUST) build
	@cd $(CURDIR) && PLATFORM=darwin-amd64  $(JUST) build
	@cd $(CURDIR) && PLATFORM=windows-amd64 $(JUST) build

build-cli-arm64:  ## 编译 linux/arm64
	@cd $(CURDIR) && PLATFORM=linux-arm64 $(JUST) build

help:  ## 显示帮助
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make \033[36m<target>\033[0m\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
