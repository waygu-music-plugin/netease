package main

import (
	"log"

	"github.com/waygu-music-plugin/netease"
	"github.com/waygu-music-plugin/sdk/desktop"
)

func main() {
	if err := desktop.RunPlatformPlugin(netease.Registration()); err != nil {
		log.Fatal(err)
	}
}
