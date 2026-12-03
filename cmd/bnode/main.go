package main
import (
	"net"
	"bufio"
	"errors"
	"regexp"
	"sync"
	"time"
	"gomqtt/mqttp"
	"gomqtt/server"
)

type Server interface {

}

func process(conn net.Conn){
	defer conn.Close()
	for {
	 	pkt ,err := mqttp.ReadPacket(conn)
		if err != nil {
			logger.Error(err.Error())
			break
	    }
		handler(pkt)
	}
 }
 
 func main() {
	// close TCP service port
	listener,err := net.Listen("tcp","0.0.0.0:9090")
	if err != nil {
	   fmt.Println("Listen tcp server failed,err:",err)
	   return
	}
 
	for{
	   // create socket connection
	   conn,err := listener.Accept()
	   if err != nil {
		  fmt.Println("Listen.Accept failed,err:",err)
		  continue
	   }
 
	   // handle connection
	   go process(conn)
	}
 }
  