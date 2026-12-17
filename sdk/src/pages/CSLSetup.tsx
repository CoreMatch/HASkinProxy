import { useState } from 'react';
import { Trans } from 'react-i18next';
import { useMatch } from 'react-router-dom';
import {
  Box,
  Button,
  Card,
  CardContent,
  Link,
  List,
  ListItem,
  ListItemText,
  TextField,
  Typography,
} from '@mui/material';
import { useSdkTranslation } from '../hooks/useSdkTranslation';

/**
 * CustomSkinLoader 接入配置页（Armorial Skin Proxy SDK 路由模块）。
 *
 * 功能与原 /customskinloader 静态页一致：生成 CustomSkinAPI
 * config.json 并复制 / 下载。CustomSkinAPI 根地址默认取
 * window.__BACKEND_URL__（Armorial 注入的主服务回源地址）+ /csl/
 * （Armorial Skin Proxy 的 relay dest），与 CSL 客户端的实际访问路径一致。
 *
 * 注意：本组件被 Armorial WebUI SDK Handler 编译进 Armorial-WebUI，只能使用 Armorial-WebUI
 * 已有的依赖（React 19 / MUI 7），且不得引用 window.location 以外的
 * 运行时环境（iframe 内嵌场景由外层 Dashboard 决定）。
 */
const BACKEND_URL = typeof window !== 'undefined' ? window.__BACKEND_URL__ : '';

export default function CSLSetup() {
  const standalone = useMatch('/customskinloader');
  const { t } = useSdkTranslation();
  const [root, setRoot] = useState(() => {
    const base = (BACKEND_URL || '').replace(/\/+$/, '');
    return `${base || window.location.origin}/csl/`;
  });
  const [copied, setCopied] = useState(false);

  const configJson = buildConfig(root);

  const handleCopy = async () => {
    await navigator.clipboard.writeText(configJson);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  const handleDownload = () => {
    const blob = new Blob([configJson], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'config.json';
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Box sx={{ maxWidth: 720, mx: 'auto', p: 3 }}>
      {standalone && (
        <Typography variant="h5" component="h1" sx={{ mb: 2 }}>
          {t('title')}
        </Typography>
      )}

      <Card sx={{ mb: 3 }}>
        <CardContent>
          <Typography variant="h6" sx={{ mb: 1 }}>
            {t('generateConfig')}
          </Typography>
          <TextField
            fullWidth
            label={t('rootLabel')}
            value={root}
            onChange={(e) => setRoot(e.target.value)}
            sx={{ mb: 2 }}
          />
          <Box
            component="pre"
            sx={{
              bgcolor: 'rgba(127,127,127,.12)',
              borderRadius: 1,
              p: 1.5,
              overflowX: 'auto',
              fontSize: '0.8rem',
              mb: 2,
            }}
          >
            {configJson}
          </Box>
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button variant="contained" onClick={handleCopy}>
              {t(copied ? 'copied' : 'copyConfig')}
            </Button>
            <Button variant="outlined" onClick={handleDownload}>
              {t('downloadConfig')}
            </Button>
          </Box>
        </CardContent>
      </Card>

      <Card>
        <CardContent>
          <Typography variant="h6" sx={{ mb: 1 }}>
            {t('instructions')}
          </Typography>
          <List dense>
            <ListItem>
              <ListItemText>
                <Trans
                  t={t}
                  i18nKey="installMod"
                  components={{
                    loader: (
                      <Link
                        href="https://github.com/xfl03/MCCustomSkinLoader"
                        target="_blank"
                        rel="noopener"
                      />
                    ),
                  }}
                />
              </ListItemText>
            </ListItem>
            <ListItem>
              <ListItemText>
                <Trans
                  t={t}
                  i18nKey="placeConfig"
                  components={{ file: <code />, directory: <code /> }}
                />
              </ListItemText>
            </ListItem>
            <ListItem>
              <ListItemText>
                {t('launchGame')}
              </ListItemText>
            </ListItem>
            <ListItem>
              <ListItemText>
                {t('checkConnection')}
              </ListItemText>
            </ListItem>
          </List>
        </CardContent>
      </Card>
    </Box>
  );
}

function buildConfig(root: string): string {
  const trimmed = root.trim();
  const normalized = trimmed && !trimmed.endsWith('/') ? `${trimmed}/` : trimmed;
  return JSON.stringify(
    {
      enable: true,
      loadlist: [
        {
          name: 'Armorial Skin Proxy',
          type: 'CustomSkinAPI',
          root: normalized,
        },
      ],
    },
    null,
    2,
  );
}
