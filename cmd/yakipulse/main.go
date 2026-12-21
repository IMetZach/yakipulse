// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package main

import (
	"os"

	"github.com/IMetZach/yakipulse/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
