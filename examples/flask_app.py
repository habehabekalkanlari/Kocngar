from flask import Flask
from adapters.artexfight import flask

app = Flask(__name__)
flask(app)


@app.get("/")
def home():
    return "origin"
