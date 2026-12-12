with open(r'L:\Projects\YTGo\ui\index.html', 'r', encoding='utf-8') as f:
    content = f.read()

old = '''<div class="player-video" id="playerVideo"></div>
      <footer class="player-bottom" id="playerBottom">'''

new = '''<div class="player-video" id="playerVideo">
        <video id="shakaVideo" autoplay playsinline webkit-playsinline></video>
      </div>
      <footer class="player-bottom" id="playerBottom">'''

new_content = content.replace(old, new)
with open(r'L:\Projects\YTGo\ui\index.html', 'w', encoding='utf-8') as f:
    f.write(new_content)

print("Replaced player-video div")
