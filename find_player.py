with open(r'L:\Projects\YTGo\ui\index.html', 'r', encoding='utf-8') as f:
    content = f.read()

start = content.find('<div class="player-video" id="playerVideo">')
print('start:', start)
if start != -1:
    end = content.find('</footer>', start)
    if end != -1:
        end += len('</footer>')
        print('length:', end - start)
        with open(r'L:\Projects\YTGo\player_section.txt', 'w', encoding='utf-8') as out:
            out.write(content[start:end])
        print('Written to player_section.txt')
