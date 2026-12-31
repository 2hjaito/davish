import type { MobileMessages, Swaps } from '.'

export default [
  ['neste computador', 'neste telefone'],
  ['Neste computador', 'Neste telefone'],
  ['deste computador', 'deste telefone'],
  ['Deste computador', 'Deste telefone'],
  ['este computador', 'este telefone'],
  ['Este computador', 'Este telefone'],
  ['seu computador', 'seu telefone'],
  ['outros computadores', 'outros dispositivos'],
  ['outro computador', 'outro dispositivo'],
  ['um computador', 'um dispositivo'],
  ['o computador', 'o telefone'],
  // Last: any other computador (dispositivo is masculine too).
  ['computadores', 'dispositivos'],
  ['computador', 'dispositivo'],
] satisfies Swaps

/** The phone app's own strings (ADR 0050), loaded only by the phone build. */
export const mobile = {
  home: 'Tela inicial',
  servers: 'Servidores',
  openServers: 'Abrir a lista de servidores',
  terminalKeys: 'Teclas do terminal',
  switchServer: (name: string) => `Trocar de servidor, agora em ${name}`,
  fingerprint: 'Usar impressão digital',
  lockOnFingerprint: 'Desbloqueie com sua impressão digital ou a senha de bloqueio.',
  importKey: 'Importar um arquivo de chave',
  tmux: 'Manter as abas no tmux',
  tmuxHint:
    'Se o servidor tiver tmux, cada aba abre numa sessão tmux nele (davish-1, davish-2…), então uma conexão perdida deixa o trabalho rodando; abrir a aba de novo volta a ela.',
  keys: 'Teclas extras',
  keysHint:
    'A fileira acima do teclado, nesta ordem: esc, tab, ctrl, alt, ← ↑ ↓ →, home, end, pgup, pgdn, paste (colar), a+ e a- (tamanho da fonte) ou qualquer texto para digitar. Toque em ctrl ou alt para a próxima tecla; toque duas vezes para manter ligado.',
  shareStatus: 'Compartilhar status',
  alertLocked: 'Um servidor precisa de atenção. Abra o Davish para ver.',
  guard: 'Pedir digital ou rosto antes de uma ação destrutiva',
  guardHint:
    'Parar, remover ou sobrescrever algo num servidor pede antes, para que um telefone deixado desbloqueado não faça isso com um toque. Um telefone sem digital ou rosto configurados não pede.',
  scanTitle: 'Escanear do computador',
  keyxReceive: 'Receber do computador',
  keyxReceiveTitle: 'Receber uma chave de um computador',
  keyxShowDigits: (computer: string) => `Digite estes dígitos em “${computer}”:`,
  keyxWaiting: 'Aguardando o computador…',
  keyxRelay:
    'A chave chega cifrada só para este telefone; o davish.app a repassa mas não consegue lê-la.',
  keyxReceived: (name: string) => `“${name}” recebida. Abra-a para usá-la em um servidor.`,
  keyxScanHint:
    'No computador, abra Chaves SSH, escolha uma chave e toque em Enviar para o telefone; depois aponte a câmera para o código.',
  keyxNotKeyCode:
    'Este não é um código de chave. No computador, abra Chaves SSH, escolha uma chave e toque em Enviar para o telefone.',
  keyxExpired: 'O código expirou antes de a chave chegar. Crie um novo no computador.',
  keyxEnded: 'O computador encerrou a transferência; nenhuma chave chegou.',
  keyxSend: 'Enviar para o computador',
  keyxSendTitle: (name: string) => `Enviar “${name}” para um computador`,
  keyxSendScanHint:
    'No computador, abra Chaves SSH, escolha Neste computador e depois Receber do telefone; então aponte a câmera para o código.',
  keyxNotSendCode:
    'Este não é um código para enviar uma chave. No computador, abra Chaves SSH e escolha Receber do telefone.',
  keyxTypeDigits: (computer: string) => `Digite os seis números que “${computer}” mostra:`,
  keyxDigitsLabel: 'Números no computador',
  keyxWrongDigits: 'Os números não coincidem. Confira e digite de novo.',
  keyxSendKey: 'Enviar a chave',
  keyxSendRelay:
    'Nada sai deste telefone até que os números coincidam. A chave vai selada só para aquele computador; o davish.app a repassa, mas não consegue lê-la.',
  keyxSent: (computer: string) => `A chave está a caminho de “${computer}”.`,
  keyxSendExpired: 'O código expirou antes de a chave ser enviada. Crie um novo no computador.',
  keyxSendTooMany: 'Números errados demais, então a transferência foi encerrada. Nada foi enviado.',
  keyxSendEnded: 'O computador encerrou a transferência. A chave não foi enviada.',
  guide: 'Como se conectar pelo telefone',
  scanHint:
    'No computador, abra Todos os servidores e escolha Enviar para o telefone; depois aponte a câmera para o código.',
  scanNoCamera:
    'O Davish não consegue usar a câmera. Permita nas configurações do telefone e tente de novo.',
  scanAdded: (n: number) =>
    `${n} ${n === 1 ? 'servidor adicionado' : 'servidores adicionados'}. Entre com uma chave criada ou importada em Chaves SSH, ou com a senha.`,
  scanNothing: 'Nada novo: estes servidores já estão aqui.',
  watch: 'Vigiar em segundo plano',
  watchHint:
    'O Davish mantém as conexões e lê os servidores a cada 30 segundos enquanto está atrás de outros apps, para que os alertas cheguem como notificações. O Android mostra que ele está rodando; usa mais bateria e dados.',
  sharedFiles: (n: number) =>
    `${n} ${n === 1 ? 'arquivo' : 'arquivos'} de outro app. Vá até a pasta e então:`,
  uploadHere: 'Enviar aqui',
  noNetwork: 'Sem rede',
  notConnected: 'Sem conexão',
  lastReadings: (when: string) => `Últimas leituras, ${when}`,
  dock: 'Dock',
  dockHint:
    'Os quatro apps na parte de baixo da tela inicial. Um app tirado do Dock vai para a grade acima.',
  dockSlot: (n: number) => `Posição ${n}`,
  allApps: 'Todos os apps',
  done: 'Concluído',
  removeFromHome: (app: string) => `Remover ${app} da tela inicial`,
  running: 'Abertos',
  widgetsIntro: 'Escolha os widgets da tela inicial, até quatro.',
  widgetOn: 'Adicionar à tela inicial',
  widgetOff: 'Remover da tela inicial',
  widgetsFull: 'A tela inicial já tem quatro widgets: remova um para adicionar outro.',
  page: (n: number, total: number) => `Página ${n} de ${total}`,
  keyOnPhone: 'Chave neste telefone',
  noKeyOnPhone: 'Ainda não há chave neste telefone: importe um arquivo de chave ou cole uma.',
  pasteKey: 'Colar uma chave',
  pasteKeyHint:
    'O texto da chave privada, por exemplo de um gerenciador de senhas. Ela fica salva só neste telefone.',
  saveKey: 'Salvar a chave',
  noAgent:
    'Um telefone não tem agente SSH nem ~/.ssh, então “automático” não funciona aqui. Escolha uma chave deste telefone ou uma senha.',
  tabs: 'Abas',
  showTabs: (n: number) => (n === 1 ? 'Abas: 1 aba' : `Abas: ${n} abas`),
} satisfies MobileMessages
