// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package routes

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/healthaudit"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/auth"
	"code.vikunja.io/api/pkg/modules/humabridge"
	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v5"
)

// Healthcare mode must not allow unaudited protocols or external error reporting.
func incompatibleHealthcareFeaturesEnabled() bool {
	return config.ServiceEnableLinkSharing.GetBool() || config.ServiceEnableCaldav.GetBool() ||
		config.WebhooksEnabled.GetBool() || config.PluginsEnabled.GetBool() ||
		config.SentryEnabled.GetBool() || config.SentryFrontendEnabled.GetBool()
}

// Only router-owned templates and numeric, named object IDs are recorded.
// No query, payload, URL, user agent, token, cookie, or reflected error.
func healthAccessEvent(c *echo.Context, id, stage string, status int) healthaudit.Event {
	method := c.Request().Method
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
	default:
		method = "OTHER"
	}
	route := c.Path()
	if route == "" {
		route = "unmatched"
	}
	e := healthaudit.Event{RequestID: id, Stage: stage, Status: status, Method: method, Route: route}
	if token, ok := c.Get("api_token").(*models.APIToken); ok {
		e.ActorID, e.CredentialID, e.AuthKind = token.OwnerID, token.ID, "api_token"
	} else if token, ok := c.Get("user").(*jwt.Token); ok && token.Valid && auth.IsUserToken(token) {
		if claims, err := auth.UserTokenClaimsFromJWT(token); err == nil {
			e.ActorID, e.AuthKind = claims.UserID, "user"
			if status >= 400 {
				e.AuthKind = "user_claim"
			}
		}
	}
	for _, key := range []string{"id", "project", "projectId", "project_id", "task", "taskId", "task_id", "attachment", "attachmentId", "attachment_id", "user", "user_id", "comment", "comment_id", "label", "label_id", "team", "team_id", "view", "bucket"} {
		if value, err := strconv.ParseInt(c.Param(key), 10, 64); err == nil && value > 0 {
			if e.ObjectIDs == nil {
				e.ObjectIDs = map[string]int64{}
			}
			e.ObjectIDs[key] = value
		}
	}
	return e
}

// Gate every API response before any bytes or headers reach the client. The
// "response_admitted" stage means authorization/handler status, not delivery.
type healthResponseWriter struct {
	http.ResponseWriter
	record              func(int) error
	response            *echo.Response
	started             bool
	failed              bool
	needsReconciliation func() bool
	requestID           string
}

func (w *healthResponseWriter) WriteHeader(status int) {
	if w.started {
		return
	}
	w.started = true
	if w.record(status) != nil {
		w.failed = true
		failureStatus := http.StatusServiceUnavailable
		// A staged receipt may already be committed. A transient 503 would
		// invite a duplicate POST; return 409 and an opaque reconciliation ID.
		if w.needsReconciliation != nil && w.needsReconciliation() {
			failureStatus = http.StatusConflict
		}
		w.response.Status = failureStatus
		for key := range w.Header() {
			w.Header().Del(key)
		}
		w.Header().Set("Cache-Control", "no-store")
		if w.requestID != "" {
			w.Header().Set("X-ADHdo-Audit-Request-ID", w.requestID)
			if failureStatus == http.StatusConflict {
				w.Header().Set("X-ADHdo-Reconcile-Before-Retry", "true")
			}
		}
		w.ResponseWriter.WriteHeader(failureStatus)
		log.Error("Healthcare access audit unavailable; response suppressed")
		return
	}
	w.ResponseWriter.WriteHeader(status)
}
func (w *healthResponseWriter) Write(p []byte) (int, error) {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	if w.failed {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

// No raw writer exposure, hijacking or streaming flush in the profile. Routes
// for protocols with their own authorization boundaries are explicitly denied.
func outsideHealthAccessScope(route string) bool {
	return strings.HasPrefix(route, "/dav") || strings.HasPrefix(route, "/.well-known/caldav") ||
		strings.HasPrefix(route, "/feeds") || strings.HasPrefix(route, "/debug") ||
		strings.Contains(route, "/notifications.atom") ||
		strings.HasPrefix(route, "/api/v2/mcp") ||
		strings.HasSuffix(route, "/ws") ||
		strings.Contains(route, "/user/export")
}

// Keep the exact typed attribution inventory explicit. A supported successful
// response with missing capture fails closed; denials and other routes have no
// claimed collection result.
func auditedTaskCollection(method, route string) bool {
	if method != http.MethodGet {
		return false
	}
	switch route {
	case "/api/v2/tasks", "/api/v2/projects/:project/tasks",
		"/api/v2/projects/:project/views/:view/tasks",
		"/api/v2/projects/:project/views/:view/buckets/tasks":
		return true
	default:
		return false
	}
}

func auditedProjectCreate(method, route string) bool {
	return method == http.MethodPost && route == "/api/v2/projects"
}

func auditedTaskCreate(method, route string) bool {
	return method == http.MethodPost && route == "/api/v2/projects/:project/tasks"
}

func projectChangeOperation(method, route string) string {
	if route != "/api/v2/projects/:id" {
		return ""
	}
	switch method {
	case http.MethodPut:
		return "put"
	case http.MethodPatch:
		return "patch"
	default:
		return ""
	}
}

// Reuse the outer trusted PATCH context only for the exact internal PUT.
func captureProjectChange(ctx context.Context, id, operation, route string, projectID int64) (context.Context, *healthaudit.ProjectChangeCapture, bool) {
	if origin, internal := humabridge.InternalDispatchRoute(ctx); internal {
		inherited := healthaudit.ProjectChangeCaptureFrom(ctx)
		if operation != "put" || origin != route || inherited == nil || !inherited.IsPatchFor(projectID) {
			return ctx, nil, true
		}
		return ctx, inherited, false
	}
	next, capture := healthaudit.WithProjectChangeCapture(ctx, id, operation, projectID)
	return next, capture, false
}

func recordProjectChange(capture *healthaudit.ProjectChangeCapture, status int, method string, event *healthaudit.Event, headers http.Header) error {
	if capture == nil {
		return nil
	}
	decision := capture.Decision(status == http.StatusNotModified && method == http.MethodPatch)
	if status >= 200 && status < 300 && decision.Outcome != "committed" {
		return errors.New("project change commit not confirmed")
	}
	event.ProjectChange = &decision
	if capture.NeedsReconciliation() && status >= 400 {
		headers.Set("X-ADHdo-Reconcile-Before-Retry", "true")
	}
	return nil
}

func userSettingsOperation(method, route string) string {
	if route == "/api/v1/user/settings/general" && method == http.MethodPost {
		return "post"
	}
	if route != "/api/v2/user/settings/general" {
		return ""
	}
	switch method {
	case http.MethodPut:
		return "put"
	case http.MethodPatch:
		return "patch"
	default:
		return ""
	}
}
func captureUserSettings(ctx context.Context, id, operation, route string) (context.Context, *healthaudit.UserSettingsCapture, bool) {
	if origin, internal := humabridge.InternalDispatchRoute(ctx); internal {
		inherited := healthaudit.UserSettingsCaptureFrom(ctx)
		if operation != "put" || origin != route || inherited == nil || !inherited.IsPatch() {
			return ctx, nil, true
		}
		return ctx, inherited, false
	}
	next, capture := healthaudit.WithUserSettingsCapture(ctx, id, operation)
	return next, capture, false
}
func recordUserSettings(capture *healthaudit.UserSettingsCapture, status int, method string, event *healthaudit.Event, headers http.Header) error {
	if capture == nil {
		return nil
	}
	decision := capture.Decision(status == http.StatusNotModified && method == http.MethodPatch)
	if status >= 200 && status < 300 && decision.Outcome != "committed" {
		return errors.New("user settings commit not confirmed")
	}
	event.UserSettings = &decision
	if capture.NeedsReconciliation() && status >= 400 {
		headers.Set("X-ADHdo-Reconcile-Before-Retry", "true")
	}
	return nil
}

func taskChangeOperation(method, route string) string {
	if method == http.MethodPost && route == "/api/v2/tasks/:task/restore" {
		return "restore"
	}
	if route != "/api/v2/tasks/:task" {
		return ""
	}
	switch method {
	case http.MethodPut:
		return "put"
	case http.MethodPatch:
		return "patch"
	case http.MethodDelete:
		return "delete"
	default:
		return ""
	}
}

// Healthcare mode must not permit alternate task-writing APIs to bypass the
// limited transactional receipt boundary. This covers task route segments,
// including v1 task creation/updates/deletes and v2 bulk, trash, child data,
// position and related variants. Unrelated mutations are not claimed covered.
func unqualifiedTaskMutation(method, route string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	if !strings.HasPrefix(route, "/api/v1/") && !strings.HasPrefix(route, "/api/v2/") {
		return false
	}
	if auditedTaskCreate(method, route) || taskChangeOperation(method, route) != "" {
		return false
	}
	// Trashing/restoring a project changes visibility for its whole subtree;
	// permanent project deletion and empty-trash may physically purge tasks,
	// attachments and related records. None uses a single-task receipt.
	switch route {
	case "/api/v1/projects/:project", "/api/v2/projects/:id", "/api/v2/projects/:id/permanent", "/api/v2/projects/deleted":
		if method == http.MethodDelete {
			return true
		}
	case "/api/v2/projects/:id/restore":
		if method == http.MethodPost {
			return true
		}
	}
	// ProjectDuplicate calls duplicateTasks in its own transaction without
	// passing through the single-task receipt hooks. Refuse both APIs
	// before dispatch, including copies of projects currently empty.
	parts := strings.Split(route, "/")
	if len(parts) == 6 && parts[3] == "projects" && parts[5] == "duplicate" {
		return true
	}
	for _, segment := range parts {
		if segment == "tasks" {
			return true
		}
	}
	return false
}

// Imports create many records outside the qualified single-object mutation
// transactions, and provider auth may perform network I/O before queueing.
// Allow only the existing authenticated, caller-scoped read-only status.
func unqualifiedImportRoute(method, route string) bool {
	if !strings.HasPrefix(route, "/api/v1/migration/") && !strings.HasPrefix(route, "/api/v2/migration/") {
		return false
	}
	parts := strings.Split(route, "/")
	return method != http.MethodGet || len(parts) != 6 || parts[5] != "status"
}

// Each request keeps its own captures and reconciliation state.
type healthcareRequestCaptures struct {
	collection          *healthaudit.TaskCollectionCapture
	userSettings        *healthaudit.UserSettingsCapture
	projectCreate       *healthaudit.ProjectCreateCapture
	projectChange       *healthaudit.ProjectChangeCapture
	taskCreate          *healthaudit.TaskCreateCapture
	taskChange          *healthaudit.TaskChangeCapture
	mutationRequestID   string
	needsReconciliation func() bool
	blocked             bool
}

func captureHealthcareRequest(c *echo.Context, id, route string, blocked bool) healthcareRequestCaptures {
	var collection *healthaudit.TaskCollectionCapture
	if auditedTaskCollection(c.Request().Method, route) {
		var ctx context.Context
		ctx, collection = healthaudit.WithTaskCollectionCapture(c.Request().Context())
		c.SetRequest(c.Request().WithContext(ctx))
	}
	var userSettings *healthaudit.UserSettingsCapture
	var projectCreate *healthaudit.ProjectCreateCapture
	var projectChange *healthaudit.ProjectChangeCapture
	var taskCreate *healthaudit.TaskCreateCapture
	var taskChange *healthaudit.TaskChangeCapture
	var mutationRequestID string
	var needsReconciliation func() bool
	if auditedProjectCreate(c.Request().Method, route) {
		var ctx context.Context
		ctx, projectCreate = healthaudit.WithProjectCreateCapture(c.Request().Context(), id)
		c.SetRequest(c.Request().WithContext(ctx))
		mutationRequestID = id
		needsReconciliation = projectCreate.NeedsReconciliation
	} else if auditedTaskCreate(c.Request().Method, route) {
		var ctx context.Context
		ctx, taskCreate = healthaudit.WithTaskCreateCapture(c.Request().Context(), id)
		c.SetRequest(c.Request().WithContext(ctx))
		mutationRequestID = id
		needsReconciliation = taskCreate.NeedsReconciliation
	} else if operation := projectChangeOperation(c.Request().Method, route); operation != "" {
		projectID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
		var ctx context.Context
		var invalid bool
		ctx, projectChange, invalid = captureProjectChange(c.Request().Context(), id, operation, route, projectID)
		blocked = blocked || invalid
		c.SetRequest(c.Request().WithContext(ctx))
		if projectChange != nil {
			mutationRequestID = projectChange.RequestID()
			needsReconciliation = projectChange.NeedsReconciliation
		}
	} else if operation := userSettingsOperation(c.Request().Method, route); operation != "" {
		var ctx context.Context
		var invalid bool
		ctx, userSettings, invalid = captureUserSettings(c.Request().Context(), id, operation, route)
		blocked = blocked || invalid
		c.SetRequest(c.Request().WithContext(ctx))
		if userSettings != nil {
			mutationRequestID = userSettings.RequestID()
			needsReconciliation = userSettings.NeedsReconciliation
		}
	} else if operation := taskChangeOperation(c.Request().Method, route); operation != "" {
		taskID, _ := strconv.ParseInt(c.Param("task"), 10, 64)
		ctx := c.Request().Context()
		if origin, internal := humabridge.InternalDispatchRoute(ctx); internal {
			// This marker is a private server-side context value,
			// not a request header. A genuine PATCH's internal PUT
			// must inherit the matching outer receipt context.
			inherited := healthaudit.TaskChangeCaptureFrom(ctx)
			if operation != "put" || origin != route || inherited == nil || !inherited.IsPatchFor(taskID) {
				blocked = true
			} else {
				taskChange = inherited
			}
		} else {
			ctx, taskChange = healthaudit.WithTaskChangeCapture(ctx, id, operation, taskID)
			c.SetRequest(c.Request().WithContext(ctx))
		}
		if taskChange != nil {
			mutationRequestID = taskChange.RequestID()
			needsReconciliation = taskChange.NeedsReconciliation
		}
	}
	return healthcareRequestCaptures{
		collection: collection, userSettings: userSettings,
		projectCreate: projectCreate, projectChange: projectChange,
		taskCreate: taskCreate, taskChange: taskChange,
		mutationRequestID: mutationRequestID, needsReconciliation: needsReconciliation, blocked: blocked,
	}
}

func (captures healthcareRequestCaptures) recordResponse(c *echo.Context, id string, status int, r *echo.Response, ledger *healthaudit.Ledger) error {
	collection, userSettings := captures.collection, captures.userSettings
	projectCreate, projectChange := captures.projectCreate, captures.projectChange
	taskCreate, taskChange := captures.taskCreate, captures.taskChange
	event := healthAccessEvent(c, id, "response_admitted", status)
	if projectCreate != nil {
		decision := projectCreate.Decision()
		if status >= 200 && status < 300 && decision.Outcome != "committed" {
			return errors.New("project creation commit not confirmed")
		}
		event.ProjectCreate = &decision
		if projectCreate.NeedsReconciliation() && status >= 400 {
			r.Header().Set("X-ADHdo-Reconcile-Before-Retry", "true")
		}
	}
	if taskCreate != nil {
		decision := taskCreate.Decision()
		if status >= 200 && status < 300 && decision.Outcome != "committed" {
			return errors.New("task creation commit not confirmed")
		}
		event.TaskCreate = &decision
		if taskCreate.NeedsReconciliation() && status >= 400 {
			r.Header().Set("X-ADHdo-Reconcile-Before-Retry", "true")
		}
	}
	if err := recordUserSettings(userSettings, status, c.Request().Method, &event, r.Header()); err != nil {
		return err
	}
	if err := recordProjectChange(projectChange, status, c.Request().Method, &event, r.Header()); err != nil {
		return err
	}
	if taskChange != nil {
		decision := taskChange.Decision(status == http.StatusNotModified && c.Request().Method == http.MethodPatch)
		if status >= 200 && status < 300 && decision.Outcome != "committed" {
			return errors.New("task change commit not confirmed")
		}
		event.TaskChange = &decision
		if taskChange.NeedsReconciliation() && status >= 400 {
			r.Header().Set("X-ADHdo-Reconcile-Before-Retry", "true")
		}
	}
	if collection != nil && status >= 200 && status < 300 {
		// No claim or sensitive response if the typed handler
		// did not record the actual admitted collection.
		result, err := collection.Result()
		if err != nil {
			return err
		}
		event.TaskCollection = result
	}
	return ledger.Append(event)
}

func healthcareAccessAudit(ledger *healthaudit.Ledger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			route := c.Path()
			if (route == "/health" || route == "/api/v2/health") && !ledger.Healthy() {
				return c.NoContent(http.StatusServiceUnavailable)
			}
			blocked := outsideHealthAccessScope(route) || unqualifiedTaskMutation(c.Request().Method, route) ||
				(c.Request().Method == http.MethodPut && route == "/api/v1/projects") ||
				(c.Request().Method == http.MethodPost && route == "/api/v1/projects/:project") || unqualifiedImportRoute(c.Request().Method, route)
			// Static UI files carry no application records; all API requests
			// including permission errors go through this middleware.
			if !blocked && !strings.HasPrefix(route, "/api/") && !strings.HasPrefix(c.Request().URL.Path, "/api/") {
				return next(c)
			}
			var random [16]byte
			if _, err := rand.Read(random[:]); err != nil {
				return c.NoContent(http.StatusServiceUnavailable)
			}
			id := hex.EncodeToString(random[:])
			if err := ledger.Append(healthAccessEvent(c, id, "attempt", 0)); err != nil {
				log.Error("Healthcare access audit unavailable; request refused")
				return c.NoContent(http.StatusServiceUnavailable)
			}
			r, err := echo.UnwrapResponse(c.Response())
			if err != nil || r.Committed {
				return c.NoContent(http.StatusServiceUnavailable)
			}
			captures := captureHealthcareRequest(c, id, route, blocked)
			if captures.mutationRequestID != "" {
				r.Header().Set("X-ADHdo-Audit-Request-ID", captures.mutationRequestID)
			}
			r.ResponseWriter = &healthResponseWriter{
				ResponseWriter: r.ResponseWriter, response: r, needsReconciliation: captures.needsReconciliation, requestID: captures.mutationRequestID,
				record: func(status int) error {
					return captures.recordResponse(c, id, status, r, ledger)
				},
			}
			if captures.blocked {
				return c.NoContent(http.StatusForbidden)
			}
			err = next(c)
			if err == nil && !r.Committed {
				// Even an empty successful handler response needs a durable decision.
				r.WriteHeader(http.StatusOK)
			}
			return err
		}
	}
}
