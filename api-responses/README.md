```
curl -s "https://tautulli.example.com/api/v2?apikey=...&cmd=get_libraries" > tautulli_libs.json
curl -s "https://sonarr.example.com/api/v3/series" -H "X-Api-Key: ..." > sonarr_series.json
curl -s "https://sonarr.example.com/api/v3/episodefile?seriesId=136" -H "X-Api-Key: ..." > cheers_episodefile.json
curl -s "https://sonarr.example.com/api/v3/episodefile?seriesId=224" -H "X-Api-Key: ..." > hawaii_episodefile.json
curl -s "https://radarr.example.com/api/v3/movie" -H "X-Api-Key: ..." > radarr_movies.json
curl -s "https://tautulli.example.com/api/v2?apikey=...&cmd=get_library_media_info&section_id=1&length=5" > tautulli_library_media_info_movies.json
curl -s "https://tautulli.example.com/api/v2?apikey=...&cmd=get_history&length=10" > tautulli_history.json
curl -s -u 'user:...' -d '<?xml version="1.0"?><methodCall><methodName>d.multicall2</methodName><params><param><value><string></string></value></param><param><value><string>main</string></value></param><param><value><string>d.hash=</string></value></param><param><value><string>d.name=</string></value></param><param><value><string>d.base_path=</string></value></param><param><value><string>d.directory=</string></value></param><param><value><string>d.size_bytes=</string></value></param><param><value><string>d.complete=</string></value></param><param><value><string>d.ratio=</string></value></param><param><value><string>d.custom1=</string></value></param><param><value><string>d.is_active=</string></value></param></params></methodCall>' https://torrents.example.com/RPC2 > rtorrent_multicall.xml
```
