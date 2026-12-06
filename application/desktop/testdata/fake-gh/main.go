package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	argsPath := os.Getenv("GH_TEST_ARGS_FILE")
	if argsPath == "" {
		fmt.Fprintln(os.Stderr, "GH_TEST_ARGS_FILE is required")
		os.Exit(2)
	}
	args, err := json.Marshal(os.Args[1:])
	if err == nil {
		err = os.WriteFile(argsPath, args, 0o600)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if message := os.Getenv("GH_TEST_ERROR"); message != "" {
		fmt.Fprintln(os.Stderr, message)
		os.Exit(1)
	}
	link := os.Getenv("GH_TEST_URL")
	if link == "" {
		link = "https://github.com/owner/repo/pull/17"
	}
	if len(os.Args) > 2 && os.Args[1] == "pr" && os.Args[2] == "view" {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"url": link})
		return
	}
	fmt.Println(link)
}
