# Controle Vacinal 1.5

Aplicativo local para Windows 10/11 (64 bits), escrito em Go, com interface HTML embutida e banco SQLite (`winsqlite3.dll` do próprio Windows). Não necessita instalação de Go, Python ou servidor externo para executar o EXE. A interface abre no navegador padrão, em um endereço privado 127.0.0.1 com token de sessão. Não utiliza internet. Ao fechar a última aba do sistema, o processo encerra automaticamente após aproximadamente 10 segundos. A opção Configurações > Encerrar aplicativo continua disponível.

## Uso
Todas as datas nos formulários são digitadas no padrão brasileiro dd/mm/aaaa. O título Controle Vacinal no cabeçalho retorna ao painel inicial. O banco mantém o formato interno ISO da versão 1.0.

1. Execute `ControleVacinal.exe` e aguarde a abertura do navegador.
2. Cadastre as crianças, informe nome e nascimento. Responsável, contato do responsável e observações são opcionais. O contato aparece na ficha individual e na impressão.
3. Abra a ficha e registre as doses confirmadas na caderneta ou exceções avaliadas pela equipe de saúde.
4. Em Calendário de vacinas, adicione etapas por idade em meses, edite ou desative as existentes. A data opcional de nascimento inicial limita quais crianças recebem a regra. Cada idade é uma etapa independente.
5. Em Configurações, faça backup e encerre o aplicativo. Banco padrão: `%LOCALAPPDATA%\ControleVacinal\vacinas.db`. O backup é baixado pelo navegador (normalmente na pasta Downloads, conforme as preferências do navegador). Para restaurar manualmente, encerre todas as instâncias, preserve uma cópia do banco atual e substitua `vacinas.db` pelo backup desejado.

### Alertas
- Vermelho: existe etapa pendente anterior a hoje.
- Laranja: existe etapa prevista hoje, sem atraso anterior.
- Amarelo: existe etapa pendente nos próximos 30 dias, sem atraso ou etapa hoje.
- Verde: sem pendência nos próximos 30 dias, inclusive quando todas as etapas cadastradas foram resolvidas.
- Cinza: nenhuma etapa configurada para a criança.

Datas são calculadas por meses civis, usando o último dia do mês quando necessário (ex.: nascimento em 31 de janeiro + 1 mês = 28 ou 29 de fevereiro). Alertas são recalculados quando a tela é aberta/atualizada. O painel inicial também atualiza ao detectar mudança de dia. Não há alertas com o aplicativo fechado.

### Cuidados
O calendário inicial contém as 26 etapas informadas pelo solicitante, dos 2 aos 15 meses. Não constitui o calendário nacional completo. A Pneumo 10/20 está em transição e COVID, influenza, rotavírus e outras vacinas exigem conferência da indicação, intervalos e limites etários. A ferramenta não calcula esquemas de resgate, intervalos mínimos entre doses nem indicações especiais. Consulte https://www.gov.br/saude/pt-br/vacinacao/calendario. A cor verde não garante imunização completa. Valide com a equipe de saúde antes de usar em atendimento.

Dados de saúde de crianças são sensíveis. O sistema não possui autenticação interna, criptografia do banco ou auditoria completa de alterações. Use somente em conta Windows restrita, com criptografia de disco, backups protegidos, acesso autorizado e validação institucional antes de uso real. Não compartilhe o banco por canais inseguros. O EXE não é assinado digitalmente; o Windows pode mostrar aviso de editor desconhecido.

## Compilação
Requer Go 1.23 ou superior para compilar. No Windows PowerShell:
```powershell
$env:GOOS='windows'
$env:GOARCH='amd64'
$env:CGO_ENABLED='0'
go build -trimpath -ldflags='-H windowsgui -s -w' -o ControleVacinal.exe .
```
Linux (testes): requer GCC e cabeçalhos SQLite3. `go test ./...` e `go build .`.

Testado neste ambiente com SQLite no Linux: cálculo de meses e fins de mês, limites dos alertas, cadastro, registro de aplicação/exceção, regra nova, desativação preservando histórico, backup íntegro e encerramento. EXE compilado para Windows x64, mas não executado em Windows neste ambiente. Faça teste em Windows com dados fictícios antes de cadastrar dados reais.

## Créditos
Desenvolvido por Lourenço Balbinotti.
- E-mail: lourencobalbinoti@gmail.com
- GitHub: https://github.com/lourencodb

Versão 1.2: créditos no rodapé, links de contato e correção da máscara de data em todos os formulários. Nenhuma alteração no banco de dados.

Versão 1.3: ícone do executável Windows em múltiplas resoluções, favicon e logo do cabeçalho com a imagem enviada. O arquivo .syso está incluído para recompilação em Windows x64; para regenerar os ícones, execute `python gerar_icone.py` com Pillow instalado. Banco de dados inalterado.

Versão 1.4: campo opcional de contato do responsável no cadastro, edição e ficha individual (inclusive impressão). Migração automática e idempotente do SQLite; os registros anteriores são preservados e o contato começa vazio. Recomenda-se fazer backup antes de atualizar.

Versão 1.5: encerramento automático após 10 segundos sem nenhuma aba conectada (SSE). Atualizar ou navegar dentro do sistema restabelece a conexão durante esse intervalo. Se o navegador não abrir ou não conectar, o processo encerra após 90 segundos. O encerramento aguarda as requisições em andamento e fecha o banco. Não altera o esquema SQLite. A detecção depende da conexão local com o navegador; suspensão do computador, descarte de abas ou interrupções podem afetá-la.
