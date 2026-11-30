package http

import (
	"encoding/json"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/docs"
	"github.com/gin-gonic/gin"
)

// swaggerFilteredSpec возвращает handler, отдающий swagger.json, отфильтрованный
// по security scheme. Пустой securityScheme — полный spec без фильтрации.
func swaggerFilteredSpec(securityScheme string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var spec map[string]interface{}
		if err := json.Unmarshal([]byte(docs.SwaggerInfo.ReadDoc()), &spec); err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}

		if securityScheme != "" {
			spec["paths"] = filterPathsByScheme(spec["paths"], securityScheme)
		}

		c.JSON(http.StatusOK, spec)
	}
}

func filterPathsByScheme(rawPaths interface{}, scheme string) map[string]interface{} {
	paths, _ := rawPaths.(map[string]interface{})
	filtered := make(map[string]interface{})

	for path, item := range paths {
		pathObj, _ := item.(map[string]interface{})
		filteredPath := make(map[string]interface{})

		for method, op := range pathObj {
			if opObj, ok := op.(map[string]interface{}); ok && operationHasScheme(opObj, scheme) {
				filteredPath[method] = op
			}
		}

		if len(filteredPath) > 0 {
			filtered[path] = filteredPath
		}
	}

	return filtered
}

func operationHasScheme(op map[string]interface{}, scheme string) bool {
	secList, ok := op["security"].([]interface{})
	if !ok {
		return false
	}
	for _, s := range secList {
		if secMap, ok := s.(map[string]interface{}); ok {
			if _, found := secMap[scheme]; found {
				return true
			}
		}
	}
	return false
}
