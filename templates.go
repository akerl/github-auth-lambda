package main

import (
	"fmt"
	"io/fs"
	"slices"

	"github.com/akerl/go-lambda/apigw/events"
	"github.com/osteele/liquid"
)

var (
	engine        *liquid.Engine
	templateNames = []string{
		"/index.html",
	}
	templates = map[string]*liquid.Template{}
)

func loadTemplate(name string) error {
	tplName := fmt.Sprintf("%s.hbs", name)
	tplFile, err := fs.ReadFile(static, tplName)
	if err != nil {
		return fmt.Errorf("template not found: %s", tplFile)
	}
	templates[name], err = engine.ParseTemplate(tplFile)
	if err != nil {
		return fmt.Errorf("template failed to parse (%s): %s", tplFile, err)
	}
	return nil
}

func loadTemplates() error {
	for _, name := range templateNames {
		err := loadTemplate(name)
		if err != nil {
			return err
		}
	}
	return nil
}

func init() {
	engine = liquid.NewEngine()
	err := loadTemplates()
	if err != nil {
		panic(err)
	}
}

func newTemplateContext(req events.Request) (map[string]any, error) {
	session, err := sm.Read(req)
	if err != nil {
		return map[string]any{}, err
	}
	orgs := make([]string, len(session.Memberships))
	idx := 0
	for org := range session.Memberships {
		orgs[idx] = org
		idx++
	}
	slices.Sort(orgs)

	tc := map[string]any{
		"request": req,
		"config":  config.TemplateData,
		"session": session,
		"orgs":    orgs,
	}
	return tc, nil
}

func execTemplate(name string, req events.Request) (string, error) {
	ctx, err := newTemplateContext(req)
	if err != nil {
		return "", err
	}

	tpl, found := templates[name]
	if !found {
		return "", fmt.Errorf("template does not exist: %s", name)
	}

	page, err := tpl.RenderString(ctx)
	return page, err
}
