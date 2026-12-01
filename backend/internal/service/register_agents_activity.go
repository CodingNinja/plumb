package service

import "plumb.app/backend/internal/service/agents"

func init() { Register(agents.ActivityContributions()...) }
