// Package main 提供 bksmartpacker 命令行入口。
package main

import (
	"os"
	"runtime"

	"github.com/pkg/errors"

	"bksmartpacker/pkg/cli"
	"bksmartpacker/pkg/cmd"
	"bksmartpacker/pkg/log"
	"bksmartpacker/pkg/version"
)

func main() {
	os.Exit(run())
}

func run() int {
	runtime.GOMAXPROCS(4)
	defer func() {
		if err := recover(); err != nil {
			log.Error("panic", "error", err)
		}
	}()
	opts, err := cli.Parse(os.Args[1:])
	if err != nil {
		log.Error("parse args failed", "error", err)
		return 1
	}
	if err := opts.Validate(); err != nil {
		log.Error("invalid args", "error", err)
		return 1
	}
	if opts.Version {
		data, err := version.Get().JSON()
		if err != nil {
			log.Error("version failed", "error", err)
			return 1
		}
		_, _ = os.Stdout.Write(append(data, '\n'))
		return 0
	}
	if opts.Inspect != "" {
		if err := cli.Inspect(opts.Inspect); err != nil {
			log.Error("inspect failed", "error", err)
			return 1
		}
		return 0
	}
	params, err := opts.Params()
	if err != nil {
		log.Error("invalid args", "error", err)
		return 1
	}
	log.Debug("build params", "params", params)
	log.Info("start BuildSMartPackage")
	if err := cmd.BuildSMartPackage(params); err != nil {
		log.Error("build failed", "error", errors.Wrap(err, "failed to build smart package"))
		return 1
	}
	log.Info("BuildSMartPackage done")
	return 0
}
