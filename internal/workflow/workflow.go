package workflow

import (
	"context"
	"github.com/certimate-go/certimate/internal/app"
)

func Setup() {
	registerWorkflowRecordEvents()
	registerRunLifecycle(app.GetApp())
}

func Teardown() {
	thisSvcInst().Shutdown(context.Background())
}
