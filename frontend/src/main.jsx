import { createRoot } from 'react-dom/client'
import App from './App'
import './styles.css'
import './search.css'

// index.html 提供空的 #root 容器。React 从 App 开始渲染整棵组件树。
createRoot(document.getElementById('root')).render(<App />)
