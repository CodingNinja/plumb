package service

import "plumb.app/backend/internal/service/repos"

func init() { Register(repos.IntegrationsContributions()...) }
