require("express")().get("/",(q,s)=>s.send("ok")).listen(process.env.PORT||3000)
