package web

import "embed"

//go:embed host/* receive/* shared/*
var FS embed.FS
