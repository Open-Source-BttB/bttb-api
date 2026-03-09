package handlers

import (
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(router *gin.RouterGroup) {
	group := router.Group("/integrations/survey-monkey")

	group.GET("/credentials", listCredentials)
	group.GET("/credentials/:id", getCredential)
	group.POST("/credentials/verify", verifyCredential)
	group.GET("/agent-survey/:agent_id", getAgentSurveyAssociation)
	group.POST("/agent-survey/:agent_id", postAgentSurveyAssociation)
	group.DELETE("/agent-survey/:agent_id", deleteAgentSurveyAssociation)
	group.GET("/surveys", listSurveys)
	group.GET("/surveys/:survey_id", getSurveyDetails)
	group.GET("/surveys/:survey_id/collectors", listSurveyCollectors)
	group.GET("/surveys/:survey_id/pages", listSurveyPages)
	group.GET("/surveys/:survey_id/pages/:page_id/questions", listSurveyPageQuestions)
	group.GET("/collectors/:collector_id/responses", listCollectorResponses)
	group.GET("/collectors/:collector_id/responses/bulk", listCollectorResponsesBulk)
	group.GET("/responses/context", getResponseContext)
	group.GET("/responses", listResponses)
	group.GET("/responses/:response_id", getResponseDetails)
	group.POST("/sync", runSync)
}
