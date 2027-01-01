# Launch drafts

## Article: What happens after an automated client finds a secret?

In our local demo, the answer takes six requests. Two discovery requests reach a temporary site. A third reaches a retry challenge. The fourth asks for repository metadata, but by then the proxy has switched the session into a synthetic application.

The fifth request finds a configuration with a token. The sixth sends the token back in an API call. The token has no privileges. It carries a keyed marker that lets the proxy connect that request to the campaign that received it.

The interesting question for a defender is whether the application still had to handle that traffic. In this run, no requests reached the origin after diversion. The proxy measured about two seconds of cumulative waiting. Those are observations from the [local demonstration](demo.gif), not a prediction about a real campaign.

The [architecture](architecture.md) keeps the generator separate from application responses. Site owners can start in observe mode, compare normal browsing with synthetic probes, then decide which thresholds make sense. The proxy is an extra layer: it cannot fix an exposed configuration file or replace application authorization.

Try the [MIT-licensed preview](https://github.com/habehabekalkanlari/Kocngar) and send us a synthetic example of a normal workflow that looks suspicious. Those examples matter as much as new detection rules.

## LinkedIn · English

What if a scanner found a token that opened nothing but told you exactly which synthetic configuration it had read?

Koçngar is a defensive Go proxy. In our six-request local demo, it diverted three requests, caught one synthetic token being reused, and sent zero requests to the application after diversion. You can replay the generated responses from the local dashboard.

The preview is open source. I'd especially welcome false-positive reports from teams testing real browsing patterns in observe mode.

https://github.com/habehabekalkanlari/Kocngar

## LinkedIn · עברית

מה קורה כשסורק מוצא אסימון שלא מעניק גישה לשום מערכת, אבל מאפשר לנו לזהות מאיזה קובץ הגדרות מדומה הוא הגיע?

Koçngar הוא פרוקסי הגנתי שכתבנו ב־Go. בהדגמה מקומית של שש בקשות, שלוש הופנו לסביבה מדומה וזיהינו שימוש חוזר באסימון. מרגע ההפניה, אף בקשה נוספת לא הגיעה לאפליקציה. בלוח הבקרה המקומי אפשר לשחזר את התשובות שנשלחו.

גרסת התצוגה המקדימה פתוחה לקהילה. נשמח במיוחד לדוגמאות שבהן גלישה רגילה סומנה בטעות כחשודה במצב תצפית.

https://github.com/habehabekalkanlari/Kocngar

## X

They came to hunt. They got trapped. Koçngar is a Go reverse proxy with synthetic decoys, canary alerts and local replay. Try the six-request demo and see what reached the origin. MIT preview: https://github.com/habehabekalkanlari/Kocngar

## 60-second screen recording

| Time | Screen | Narration |
|---|---|---|
| 0–10 | Local site and dashboard | A normal visit goes straight through. |
| 10–20 | Run the isolated demo | Watch the score rise across three discovery routes. |
| 20–30 | Repo and configuration responses | These records came from offline templates. |
| 30–40 | Reused marker in timeline | This token only works as a signal. |
| 40–50 | Report and JSON replay | Check the response and count origin requests after diversion. |
| 50–60 | README and repository | Measure your own traffic in observe mode first. |
