import { mount } from 'svelte';
import '@fontsource-variable/inter/wght.css';
import '@fontsource-variable/vazirmatn/wght.css';
import './tokens.css';
import App from './App.svelte';

const target = document.getElementById('app');
if (target) mount(App, { target });
