package hostrule

import "github.com/gin-gonic/gin"

type ProjectGroupRouter struct{}

func (s *ProjectGroupRouter) InitProjectGroupRouter(Router *gin.RouterGroup) {
	projectGroupRouter := Router.Group("projectGroup")
	{
		projectGroupRouter.POST("createProjectGroup", projectGroupApi.CreateProjectGroup)
		projectGroupRouter.DELETE("deleteProjectGroup", projectGroupApi.DeleteProjectGroup)
		projectGroupRouter.PUT("updateProjectGroup", projectGroupApi.UpdateProjectGroup)
		projectGroupRouter.GET("findProjectGroup", projectGroupApi.FindProjectGroup)
		projectGroupRouter.GET("getProjectGroupList", projectGroupApi.GetProjectGroupList)
	}
}
