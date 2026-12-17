package core

import "hantra/internal/sshx"

func newDeployKey(comment string) (*sshx.KeyPair, error) { return sshx.GenerateKey(comment) }
