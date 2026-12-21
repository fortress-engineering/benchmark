package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
)

type processor struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Scanner
}

func start(path string) (*processor, error) {
	cmd := exec.Command(path)
	cmd.Env = []string{"LANG=C"}
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		return nil, err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(nil, 16<<20)
	return &processor{cmd, stdin, scanner}, nil
}

func (p *processor) stop() {
	_ = p.input.Close()
	_ = p.cmd.Process.Kill()
	_ = p.cmd.Wait()
}

func (p *processor) call(ctx context.Context, body []byte) ([]byte, error) {
	finished := make(chan struct{})
	var result []byte
	var err error
	go func() {
		defer close(finished)
		if _, err = p.input.Write(append(body, '\n')); err != nil {
			return
		}
		if !p.output.Scan() {
			err = errors.New("profile did not return a complete response")
			return
		}
		result = append([]byte(nil), p.output.Bytes()...)
		var envelope struct {
			Code  string
			State map[string]json.RawMessage
		}
		if json.Unmarshal(result, &envelope) != nil || envelope.Code == "" || envelope.State == nil {
			err = errors.New("invalid profile response")
		}
	}()
	select {
	case <-finished:
		return result, err
	case <-ctx.Done():
		_ = p.cmd.Process.Kill()
		<-finished
		return nil, ctx.Err()
	}
}
