package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Unit struct {
	ID           int    `json:"id"`
	Block        string `json:"block"`
	RoomNumber   string `json:"room_number"`
	ResidentName string `json:"resident_name"`
}

func main() {
	units := []Unit{
		{ID: 1, Block: "Block A", RoomNumber: "101", ResidentName: "Abebe Kebede"},
	}

	r := gin.Default()

	r.GET("/units", func(c *gin.Context) {
		c.JSON(http.StatusOK, units)
	})

	r.POST("/units", func(c *gin.Context) {
		var newUnit Unit

		if err := c.ShouldBindJSON(&newUnit); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		newUnit.ID = len(units) + 1
		units = append(units, newUnit)

		c.JSON(http.StatusCreated, newUnit)
	})

	r.Run(":8080")
}
