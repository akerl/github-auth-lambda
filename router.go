package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"
	"log"
	"net/http"

	"github.com/akerl/github-auth-lambda/session"
	"github.com/akerl/go-lambda/apigw/events"
	"github.com/google/go-github/v25/github"
	"github.com/google/uuid"
)

func fail(msg string) (events.Response, error) {
	var id string
	u, err := uuid.NewRandom()
	if err == nil {
		id = u.String()
	} else {
		id = "uuid_gen_failed"
	}
	log.Printf("%s %s", id, msg)
	userError := fmt.Sprintf("server error while processing request: %s", id)
	return events.Fail(userError)
}

//revive:disable-next-line:line-length-limit
func success(req events.Request, sess session.Session) (events.Response, error) {
	target := sess.Target
	sess.Target = ""
	return redirect(req, sess, target)
}

//revive:disable-next-line:line-length-limit
func redirect(req events.Request, sess session.Session, target string) (events.Response, error) {
	respTarget := target
	if respTarget == "" {
		respTarget = "https://" + req.Headers["Host"]
	}

	cookie, err := sm.Write(sess)
	if err != nil {
		return fail(fmt.Sprintf("error encoding cookie: %s", err))
	}

	return events.Response{
		StatusCode: http.StatusSeeOther,
		Headers: map[string]string{
			"Location":   respTarget,
			"Set-Cookie": cookie,
		},
	}, nil
}

func defaultHandler(req events.Request) (events.Response, error) {
	return events.Redirect("https://"+req.Headers["Host"], http.StatusSeeOther)
}

func indexHandler(req events.Request) (events.Response, error) {
	page, err := execTemplate("/index.html", req)
	if err != nil {
		return fail(fmt.Sprintf("failed to exec template: %s", err))
	}
	return events.Response{
		StatusCode: http.StatusOK,
		Body:       page,
		Headers: map[string]string{
			"Content-Type": "text/html; charset=utf-8",
		},
	}, nil
}

func faviconHandler(req events.Request) (events.Response, error) {
	favicon, err := fs.ReadFile(static, "favicon.ico")
	if err != nil {
		return missingHandler(req)
	}

	encodedFavicon := base64.StdEncoding.EncodeToString(favicon)
	return events.Response{
		StatusCode: http.StatusOK,
		Body:       encodedFavicon,
		Headers: map[string]string{
			"Content-Type": "image/x-icon",
		},
		IsBase64Encoded: true,
	}, nil
}

func missingHandler(_ events.Request) (events.Response, error) {
	return events.Respond(http.StatusNotFound, "resource does not exist")
}

func authHandler(req events.Request) (events.Response, error) {
	sess, err := sm.Read(req)
	if err != nil {
		return fail(fmt.Sprintf("failed loading session cookie: %s", err))
	}

	if sess.Login != "" {
		return success(req, sess)
	}

	if sess.Target == "" {
		sess.Target = req.QueryStringParameters["redirect"]
	}

	err = sess.SetNonce()
	if err != nil {
		return fail(fmt.Sprintf("failed to generate nonce: %s", err))
	}

	url := oauthCfg.AuthCodeURL(sess.Nonce)

	return redirect(req, sess, url)
}

func logoutHandler(req events.Request) (events.Response, error) {
	return redirect(req, session.Session{}, "")
}

//revive:disable-next-line:cognitive-complexity
func callbackHandler(req events.Request) (events.Response, error) {
	sess, err := sm.Read(req)
	if err != nil {
		return fail(fmt.Sprintf("failed loading session cookie: %s", err))
	}

	if sess.Login != "" {
		return success(req, sess)
	}

	actual := req.QueryStringParameters["state"]

	if sess.Nonce == "" {
		log.Print("callback hit with no nonce")
		target := "https://" + req.Headers["Host"]
		return events.Redirect(target, http.StatusSeeOther)
	} else if sess.Nonce != actual {
		return fail("nonce mismatch")
	}

	code := req.QueryStringParameters["code"]
	token, err := oauthCfg.Exchange(context.Background(), code)
	if err != nil {
		return fail(
			fmt.Sprintf("there was an issue getting your token: %s", err),
		)
	}

	if !token.Valid() {
		return fail("retreived invalid token")
	}

	client := github.NewClient(oauthCfg.Client(context.Background(), token))

	user, _, err := client.Users.Get(context.Background(), "")
	if err != nil {
		return fail(fmt.Sprintf("error getting name: %s", err))
	}
	sess.Login = *user.Login

	teams, _, err := client.Teams.ListUserTeams(
		context.Background(),
		&github.ListOptions{},
	)
	if err != nil {
		return fail(fmt.Sprintf("error getting teams: %s", err))
	}
	sess.Memberships = make(map[string][]string)
	for _, t := range teams {
		org := *t.Organization.Login
		sess.Memberships[org] = append(sess.Memberships[org], *t.Slug)
	}

	return success(req, sess)
}
