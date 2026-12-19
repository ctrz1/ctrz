//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"syscall"

	"ctrz/fs"
	"ctrz/mount"
	"ctrz/network"
	"ctrz/spec"
	"ctrz/utils"
)

func ctrzInit() {
	dir, err := utils.CtrzStateDir()
	if err != nil {
		log.Fatal(err)
	}
	cont, err := readSpec()
	if err != nil {
		log.Fatal(err)
	}

	containerIP := cont.IP
	cmd := os.Args[2]
	args := os.Args[2:]

	rootfs := filepath.Join(dir, "containers", cont.ID, "rootfs")

	if err := fs.MountVolumes(cont.Volumes, rootfs); err != nil {
		log.Fatalf("Error mounting volumes: %v\n", err)
	}

	if err := os.MkdirAll("/root", 0o755); err != nil {
		log.Fatalf("Error creating user home /root: %v\n", err)
	}

	if err := mount.Proc(rootfs); err != nil {
		log.Fatal(err)
	}

	if err := mount.Dev(rootfs); err != nil {
		fmt.Print(err)
	}

	if err := mount.PrepHost(rootfs); err != nil {
		log.Fatal(err)
	}

	if err := syscall.Sethostname([]byte(filepath.Base(cmd))); err != nil {
		log.Fatalf("Error setting new hostname: %v\n", err)
	}

	if err := mount.Etc(cont.Resolv); err != nil {
		log.Fatal(err)
	}

	manager, err := network.New("10.200.1.0/24", "ctrz-br0", "ctrz0")
	if err != nil {
		log.Fatal(err)
	}

	if err := manager.SetupNetns(containerIP, cont.ExposePorts); err != nil {
		log.Fatal("run failed: ", err)
	}

	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "no command specified")
		os.Exit(1)
	}

	env, err := mount.Environment(cont.Env)
	if err != nil {
		log.Fatalf("Error setting environment: %v\n", err)
	}

	err = syscall.Exec(cont.CmdPath, args, env)
	if err != nil {
		log.Fatal("exec failed: ", err)
	}
}

func readSpec() (socket spec.ContainerSocket, err error) {
	r := os.NewFile(3, "ctrz-handshake")
	defer func() {
		err = errors.Join(err, r.Close())
	}()

	var cont spec.ContainerSocket
	if err := json.NewDecoder(r).Decode(&cont); err != nil {
		return cont, fmt.Errorf("reading container spec (did the parent abort?): %w", err)
	}
	return cont, nil
}
