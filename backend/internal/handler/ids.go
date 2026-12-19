package handler

import (
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// idParam reads an ObjectID from the URL. On a bad id it answers 400 and returns false.
func idParam(c *gin.Context, name string) (bson.ObjectID, bool) {
	id, err := bson.ObjectIDFromHex(c.Param(name))
	if err != nil {
		BadRequest(c, "invalid "+name)
		return bson.ObjectID{}, false
	}
	return id, true
}
