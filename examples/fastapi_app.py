from fastapi import FastAPI
from adapters.artexfight import fastapi

app = FastAPI()
fastapi(app)


@app.get("/")
def home():
    return {"site": "origin"}
